-- Script 7 of docs/database-schema.md: Many schools and first-time registration. Copied as written; never edited once applied.
-- +goose Up
-- +goose StatementBegin
-- Run after the six scripts above, while the database is empty

-- The Go server sets this once per transaction: SET LOCAL app.school_id = '...'
CREATE FUNCTION current_school() RETURNS uuid LANGUAGE sql STABLE AS
$$ SELECT nullif(current_setting('app.school_id', true), '')::uuid $$;

ALTER TABLE school ADD COLUMN npsn text NOT NULL UNIQUE   -- national school number
  CHECK (npsn ~ '^[0-9A-Z]{8}$');
ALTER TABLE school ADD COLUMN slug text NOT NULL UNIQUE   -- school address, e.g. sma1.example.id
  CHECK (slug ~ '^[a-z0-9-]{2,40}$');
ALTER TABLE school ADD COLUMN is_active boolean NOT NULL DEFAULT true;

-- 1. Every table a school owns carries school_id
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['user_role','rubric_criterion','criterion_band',
    'household_member','consent','home_location','assessment','assessment_score',
    'survey','decision','document','application_event','import_row',
    'case_outcome','suggestion','score_override','location_reading',
    'application_snapshot','check_result','approval_step','approval_step_user',
    'approval_vote'] LOOP
    EXECUTE format('ALTER TABLE %I ADD COLUMN school_id uuid NOT NULL
                    DEFAULT current_school() REFERENCES school', t);
  END LOOP;
END $$;

-- Who may do what: a person has roles, a role has rights, a right has a reach. All are rows.
-- Approving is not here: the approval workflow names its people
CREATE TABLE role (
  school_id  uuid NOT NULL REFERENCES school,
  code       text NOT NULL CHECK (code ~ '^[A-Z][A-Z0-9_]{1,39}$'),
  label      text NOT NULL,                  -- shown on screen
  kind       text NOT NULL CHECK (kind IN ('APPLICANT','STAFF')),
  is_active  boolean NOT NULL DEFAULT true,  -- switched off, never deleted
  PRIMARY KEY (school_id, code),
  UNIQUE (school_id, code, kind)
);
CREATE TABLE role_permission (
  school_id   uuid NOT NULL REFERENCES school,
  role        text NOT NULL,
  kind        text NOT NULL,
  permission  text NOT NULL CHECK (permission IN
              ('APPLICATION_FILL','APPLICATION_READ','CASE_CHECK','NIK_OPEN','VISIT_RECORD',
               'VISIT_ASSIGN','SCORE_OVERRIDE','FORMULA_PROPOSE','RESULT_PROPOSE','RESULT_EXPORT',
               'REPORT_READ','STUDENT_LIST','PERIOD_MANAGE','SETTINGS_MANAGE','WORKFLOW_MANAGE',
               'ACCESS_MANAGE')),
  reach       text NOT NULL CHECK (reach IN ('OWN','ASSIGNED','SCHOOL')),
  granted_by  uuid,                          -- null: set at registration
  granted_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (school_id, role, permission),
  FOREIGN KEY (school_id, role, kind) REFERENCES role (school_id, code, kind),
  FOREIGN KEY (school_id, granted_by) REFERENCES user_account (school_id, id),
  -- whatever the settings say, a family only ever reaches its own application
  CHECK (kind = 'STAFF' OR (reach = 'OWN'
         AND permission IN ('APPLICATION_FILL','APPLICATION_READ'))),
  CHECK (kind = 'APPLICANT' OR permission <> 'APPLICATION_FILL')
);
ALTER TABLE user_role DROP CONSTRAINT user_role_role_check;
ALTER TABLE user_role ADD FOREIGN KEY (school_id, role) REFERENCES role (school_id, code);

-- One account is a family's or a staff member's, never both
CREATE FUNCTION keep_accounts_apart() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM 1 FROM user_account WHERE school_id = NEW.school_id AND id = NEW.user_id FOR UPDATE;
  IF (SELECT count(DISTINCT r.kind) FROM role r WHERE r.school_id = NEW.school_id
      AND r.code IN (SELECT NEW.role UNION ALL SELECT u.role FROM user_role u
                     WHERE u.school_id = NEW.school_id AND u.user_id = NEW.user_id)) > 1 THEN
    RAISE EXCEPTION 'an account cannot be both applicant and staff';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER accounts_apart BEFORE INSERT OR UPDATE ON user_role
  FOR EACH ROW WHEN (current_user <> 'aid_import') EXECUTE FUNCTION keep_accounts_apart();

-- What a person may do now: the widest reach over all roles. The server asks this on every request
CREATE VIEW user_right AS
SELECT u.school_id, u.user_id, p.permission,
       CASE max(array_position(ARRAY['OWN','ASSIGNED','SCHOOL'], p.reach))
         WHEN 3 THEN 'SCHOOL' WHEN 2 THEN 'ASSIGNED' ELSE 'OWN' END AS reach
FROM user_role u
JOIN user_account a    ON a.school_id = u.school_id AND a.id = u.user_id AND a.is_active
JOIN role r            ON r.school_id = u.school_id AND r.code = u.role AND r.is_active
JOIN role_permission p ON p.school_id = u.school_id AND p.role = u.role
GROUP BY u.school_id, u.user_id, p.permission;

-- 2. Every key and every link starts with school_id, so a link cannot leave its
--    school, and tables can later be split by school without changing a key
DO $$
DECLARE r record;
BEGIN
  CREATE TEMP TABLE owned ON COMMIT DROP AS
    SELECT attrelid AS t FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid
    WHERE a.attname = 'school_id' AND c.relkind = 'r'
      AND c.relnamespace = 'public'::regnamespace;
  CREATE TEMP TABLE link ON COMMIT DROP AS
    SELECT c.conname, c.conrelid::regclass AS child, c.confrelid::regclass AS parent,
           substring(pg_get_constraintdef(c.oid) FROM ' ON DELETE .*$') AS on_delete,
           ARRAY(SELECT attname::text FROM unnest(c.conkey) WITH ORDINALITY k(n, o)
                 JOIN pg_attribute ON attrelid = c.conrelid AND attnum = n ORDER BY o) AS cols,
           ARRAY(SELECT attname::text FROM unnest(c.confkey) WITH ORDINALITY k(n, o)
                 JOIN pg_attribute ON attrelid = c.confrelid AND attnum = n ORDER BY o) AS refs
    FROM pg_constraint c
    WHERE c.contype = 'f' AND c.conrelid IN (SELECT t FROM owned)
      AND c.confrelid IN (SELECT t FROM owned);
  FOR r IN SELECT * FROM link LOOP
    EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I', r.child, r.conname);
  END LOOP;

  FOR r IN SELECT conrelid::regclass AS t, conname FROM pg_constraint   -- becomes the primary key
           WHERE contype = 'u' AND conrelid IN (SELECT t FROM owned)
             AND pg_get_constraintdef(oid) = 'UNIQUE (school_id, id)' LOOP
    EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I', r.t, r.conname);
  END LOOP;
  FOR r IN SELECT c.oid, i.indrelid::regclass AS t, i.indexrelid::regclass AS idx, c.conname,
                  pg_get_constraintdef(c.oid) AS con, pg_get_indexdef(i.indexrelid) AS def
           FROM pg_index i LEFT JOIN pg_constraint c
             ON c.conindid = i.indexrelid AND c.contype IN ('p', 'u')
           WHERE i.indisunique AND i.indrelid IN (SELECT t FROM owned)
             AND NOT EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = i.indrelid
                             AND a.attname = 'school_id' AND a.attnum = ANY (i.indkey)) LOOP
    IF r.conname IS NULL THEN
      EXECUTE format('DROP INDEX %s', r.idx);
      EXECUTE regexp_replace(r.def, '\(', '(school_id, ');
    ELSE
      EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I, ADD CONSTRAINT %I %s', r.t,
                     r.conname, r.conname, regexp_replace(r.con, '\(', '(school_id, '));
    END IF;
  END LOOP;

  FOR r IN SELECT * FROM link LOOP
    IF r.cols[1] <> 'school_id' THEN
      r.cols := ARRAY['school_id'] || r.cols;  r.refs := ARRAY['school_id'] || r.refs;
    END IF;
    EXECUTE format('ALTER TABLE %s ADD CONSTRAINT %I FOREIGN KEY (%s) REFERENCES %s (%s) %s',
                   r.child, r.conname, array_to_string(r.cols, ', '), r.parent,
                   array_to_string(r.refs, ', '), r.on_delete);
  END LOOP;
END $$;
ALTER TABLE case_feature ADD FOREIGN KEY (school_id, batch_id)
  REFERENCES import_batch (school_id, id);

-- A file can only be of a kind the school has set up
ALTER TABLE document ADD FOREIGN KEY (school_id, type) REFERENCES evidence_type (school_id, code);

-- Files of one school live under its own folder in object storage
ALTER TABLE document ADD CHECK (starts_with(storage_key, school_id::text || '/'));

-- 3. The server's login sees only the current school
CREATE ROLE aid_app NOLOGIN;
GRANT SELECT ON school, region TO aid_app;
DO $$
DECLARE t regclass;
BEGIN
  FOR t IN
    SELECT attrelid::regclass FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid
    WHERE a.attname = 'school_id' AND c.relkind = 'r'
      AND c.relnamespace = 'public'::regnamespace
  LOOP
    EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY one_school ON %s
                    USING (school_id = current_school())
                    WITH CHECK (school_id = current_school())', t);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %s TO aid_app', t);
  END LOOP;
END $$;
REVOKE UPDATE, DELETE ON application_event FROM aid_app;
REVOKE UPDATE, DELETE ON location_reading, application_snapshot, check_result FROM aid_app;
REVOKE UPDATE, DELETE ON approval_request, approval_vote FROM aid_app;
REVOKE DELETE ON score_override, document, decision FROM aid_app;
REVOKE UPDATE, DELETE ON encryption_key FROM aid_app;   -- a lost key loses every NIK it locked
GRANT UPDATE (locked_key, master_key_id, retired_at) ON encryption_key TO aid_app;
-- Release 1: the two seeded roles are fixed. A later release opens them with one GRANT
REVOKE INSERT, UPDATE, DELETE ON role, role_permission FROM aid_app;

-- A school may read the list of schools but change only itself
ALTER TABLE school ENABLE ROW LEVEL SECURITY;
CREATE POLICY read_all   ON school FOR SELECT USING (true);
CREATE POLICY own_school ON school FOR UPDATE USING (id = current_school());
GRANT UPDATE (name, slug, location) ON school TO aid_app;

-- Loads a school that moves in from another server; used for nothing else
CREATE POLICY import_school ON school FOR INSERT TO aid_import WITH CHECK (id = current_school());
GRANT SELECT, INSERT ON ALL TABLES IN SCHEMA public TO aid_import;
GRANT UPDATE ON rubric TO aid_import;

ALTER VIEW location_check  SET (security_invoker = true);
ALTER VIEW village_summary SET (security_invoker = true);
ALTER VIEW effective_score SET (security_invoker = true);
ALTER VIEW evidence_hint   SET (security_invoker = true);
ALTER VIEW result_list     SET (security_invoker = true);
ALTER VIEW identity_match  SET (security_invoker = true);
ALTER VIEW user_right      SET (security_invoker = true);
GRANT SELECT ON location_check, village_summary, effective_score, evidence_hint,
  result_list, identity_match, user_right TO aid_app;

-- 4. First-time registration. The same step works on a school server and in the cloud
CREATE TABLE installation (
  only_row         boolean PRIMARY KEY DEFAULT true CHECK (only_row),
  id               uuid NOT NULL DEFAULT gen_random_uuid(),
  mode             text NOT NULL DEFAULT 'ONE_SCHOOL'
                   CHECK (mode IN ('ONE_SCHOOL','MANY_SCHOOLS')),
  setup_code_hash  bytea,          -- one-time code, shown only on the server console
  setup_expires_at timestamptz,
  CHECK (num_nonnulls(setup_code_hash, setup_expires_at) IN (0, 2))
);
INSERT INTO installation DEFAULT VALUES;

CREATE FUNCTION register_school(
  p_code text, p_npsn text, p_name text, p_slug text, p_lon float8, p_lat float8,
  p_admin_login text, p_admin_hash text, p_admin_name text
) RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE i installation; v_school uuid; v_admin uuid;
BEGIN
  SELECT * INTO i FROM installation FOR UPDATE;      -- two people cannot register at once
  IF i.mode = 'ONE_SCHOOL' AND EXISTS (SELECT 1 FROM school) THEN
    RAISE EXCEPTION 'this server already has its school';
  END IF;
  IF i.setup_code_hash IS NULL OR i.setup_expires_at < now()
     OR i.setup_code_hash <> sha256(convert_to(p_code, 'UTF8')) THEN
    RAISE EXCEPTION 'setup code is wrong or has expired';
  END IF;
  INSERT INTO school (npsn, name, slug, location)
  VALUES (p_npsn, p_name, p_slug,
          ST_SetSRID(ST_MakePoint(p_lon, p_lat), 4326)::geography)
  RETURNING id INTO v_school;                        -- UUID v4, never changes again
  INSERT INTO user_account (school_id, login, password_hash, full_name)
  VALUES (v_school, p_admin_login, p_admin_hash, p_admin_name) RETURNING id INTO v_admin;
  INSERT INTO role (school_id, code, label, kind) VALUES
    (v_school, 'APPLICANT', 'Pemohon', 'APPLICANT'),
    (v_school, 'ASSESSOR', 'Petugas penilai', 'STAFF');
  INSERT INTO role_permission (school_id, role, kind, permission, reach) VALUES
    (v_school, 'APPLICANT', 'APPLICANT', 'APPLICATION_FILL', 'OWN'),
    (v_school, 'APPLICANT', 'APPLICANT', 'APPLICATION_READ', 'OWN'),
    (v_school, 'ASSESSOR', 'STAFF', 'VISIT_RECORD', 'ASSIGNED');
  INSERT INTO role_permission (school_id, role, kind, permission, reach)
  SELECT v_school, 'ASSESSOR', 'STAFF', p, 'SCHOOL'
  FROM unnest(ARRAY['APPLICATION_READ','CASE_CHECK','NIK_OPEN','VISIT_ASSIGN','SCORE_OVERRIDE',
                    'FORMULA_PROPOSE','RESULT_PROPOSE','RESULT_EXPORT','REPORT_READ',
                    'STUDENT_LIST','PERIOD_MANAGE','SETTINGS_MANAGE','WORKFLOW_MANAGE',
                    'ACCESS_MANAGE']) p;
  INSERT INTO user_role (school_id, user_id, role)
  VALUES (v_school, v_admin, 'ASSESSOR');
  -- start with one approval step per action, approved by the first assessor
  WITH w AS (
    INSERT INTO approval_workflow (school_id, action, version, is_active)
    SELECT v_school, a, 1, true
    FROM unnest(ARRAY['DECISION','SCORE_OVERRIDE','FORMULA','REOPEN']) a RETURNING id
  ), s AS (
    INSERT INTO approval_step (school_id, workflow_id, step_no, name)
    SELECT v_school, id, 1, 'Approval' FROM w RETURNING id
  )
  INSERT INTO approval_step_user (school_id, step_id, user_id)
  SELECT v_school, id, v_admin FROM s;
  INSERT INTO step_policy (school_id, step, level)
  SELECT v_school, s, CASE WHEN s = 'COMPLETENESS' THEN 'AUTO' ELSE 'MANUAL' END
  FROM unnest(ARRAY['COMPLETENESS','SKTM','HOUSE_PHOTOS','LOCATION',
                    'SURVEY_SELECTION','SURVEY_PLANNING','DECISION_LIST']) s;
  INSERT INTO evidence_type (school_id, code, label, accepts, max_files, counts_toward,
                             caption_rule, quick_captions, record_position, sort_no) VALUES
    (v_school, 'SKTM', 'SKTM', 'BOTH', 1, NULL, 'OFF', '{}', false, 1),
    (v_school, 'HOUSE_OUTSIDE', 'Foto luar rumah', 'PHOTO', 10, NULL, 'OPTIONAL',
     '{Tampak depan,Tampak samping,Tampak belakang,Halaman}', true, 2),
    (v_school, 'HOUSE_INSIDE', 'Foto dalam rumah', 'PHOTO', 10, 'HOUSE_OUTSIDE', 'OPTIONAL',
     '{Ruang tamu,Kamar tidur,Dapur,Kamar mandi}', true, 3),       -- 10 house photos in total
    (v_school, 'FAMILY_CARD', 'Kartu Keluarga', 'BOTH', 1, NULL, 'OFF', '{}', false, 4),
    (v_school, 'INCOME_PROOF', 'Bukti penghasilan', 'BOTH', 3, NULL, 'OPTIONAL', '{}', false, 5),
    (v_school, 'SOCIAL_AID_CARD', 'Kartu KIP, PKH atau KKS', 'BOTH', 3, NULL, 'OPTIONAL', '{}', false, 6),
    (v_school, 'SURVEY_PHOTO', 'Foto kunjungan', 'PHOTO', 10, NULL, 'OPTIONAL', '{}', true, 7),
    (v_school, 'OTHER', 'Lainnya', 'BOTH', 3, NULL, 'REQUIRED', '{}', false, 8);
  INSERT INTO survey_question (school_id, code, label, kind, options, is_required, sort_no) VALUES
    (v_school, 'ADDRESS_MATCHES', 'Alamat sesuai dengan data?', 'YES_NO', '{}', true, 1),
    (v_school, 'PEOPLE_AT_HOME', 'Jumlah orang yang tinggal di rumah', 'NUMBER', '{}', true, 2),
    (v_school, 'PARENT_INCOME', 'Penghasilan orang tua per bulan (Rp)', 'NUMBER', '{}', true, 3),
    (v_school, 'PARENT_WORK', 'Pekerjaan orang tua', 'TEXT', '{}', true, 4),
    (v_school, 'HOUSE_STATUS', 'Status rumah', 'CHOICE', '{Sewa,Menumpang,Milik sendiri}', true, 5),
    (v_school, 'FLOOR', 'Jenis lantai', 'CHOICE', '{Tanah,Semen,Keramik,Lainnya}', true, 6),
    (v_school, 'WALL', 'Jenis dinding', 'CHOICE', '{Bambu,Kayu,Tembok,Lainnya}', true, 7),
    (v_school, 'ROOF', 'Jenis atap', 'CHOICE', '{Seng,Asbes,Genteng,Lainnya}', true, 8),
    (v_school, 'BATHROOM', 'Kamar mandi', 'CHOICE', '{Sendiri,Bersama,Tidak ada}', true, 9),
    (v_school, 'NOTES', 'Catatan lain', 'TEXT', '{}', false, 10);
  UPDATE installation SET setup_code_hash = NULL, setup_expires_at = NULL;
  RETURN v_school;
END $$;
REVOKE ALL ON FUNCTION register_school FROM PUBLIC;
GRANT EXECUTE ON FUNCTION register_school TO aid_app;

-- +goose StatementEnd
