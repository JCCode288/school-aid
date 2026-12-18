-- Script 5 of docs/database-schema.md: Evidence and automation. Copied as written; never edited once applied.
-- +goose Up
-- +goose StatementBegin
-- Run after the formula script

-- 1. What the applicant must upload, set per aid period
ALTER TABLE aid_period ADD COLUMN required_evidence text[] NOT NULL
  DEFAULT ARRAY['HOUSE_OUTSIDE','HOUSE_INSIDE'];  -- the SKTM is optional
ALTER TABLE consent ADD COLUMN allows_training boolean NOT NULL DEFAULT false;

-- 2. Every position the phone reports, exactly as reported
CREATE TABLE location_reading (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  application_id  uuid NOT NULL REFERENCES application,
  purpose         text NOT NULL CHECK (purpose IN ('FORM_OPENED','PHOTO','HOME_PIN','SURVEY')),
  permission      text NOT NULL CHECK (permission IN ('GRANTED','DENIED','UNAVAILABLE')),
  point           geography(Point, 4326),
  accuracy_m      real CHECK (accuracy_m >= 0),
  device_time     timestamptz,
  raw             jsonb NOT NULL DEFAULT '{}',    -- the full answer from the browser
  recorded_at     timestamptz NOT NULL DEFAULT now(),
  CHECK ((permission = 'GRANTED') = (point IS NOT NULL))
);

-- 3. The whole form as sent, kept for every submission
CREATE TABLE application_snapshot (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  application_id  uuid NOT NULL REFERENCES application,
  version         int  NOT NULL CHECK (version > 0),
  payload         jsonb NOT NULL                  -- never holds a readable NIK or KK number
                  CHECK (NOT payload @? '$.**.nik' AND NOT payload @? '$.**.family_card_no'),
  app_version     text NOT NULL,
  sent_at         timestamptz NOT NULL DEFAULT now(),
  UNIQUE (application_id, version)
);

-- 4. Kinds of evidence are settings, not code. The app builds its upload screen from these rows
CREATE TABLE evidence_type (
  school_id       uuid NOT NULL REFERENCES school,
  code            text NOT NULL CHECK (code ~ '^[A-Z][A-Z0-9_]{1,39}$'),
  label           text NOT NULL,                  -- shown to the family
  instructions    text NOT NULL DEFAULT '',
  accepts         text NOT NULL DEFAULT 'PHOTO' CHECK (accepts IN ('PHOTO','FILE','BOTH')),
  min_files       smallint NOT NULL DEFAULT 1 CHECK (min_files > 0),   -- when it is required
  max_files       smallint NOT NULL DEFAULT 1,
  counts_toward   text,                           -- shares the max_files of this other kind
  caption_rule    text NOT NULL DEFAULT 'OFF' CHECK (caption_rule IN ('OFF','OPTIONAL','REQUIRED')),
  quick_captions  text[] NOT NULL DEFAULT '{}',   -- one tap fills the caption
  record_position boolean NOT NULL DEFAULT false, -- save where the phone is at each photo
  sort_no         smallint NOT NULL DEFAULT 0,
  is_active       boolean NOT NULL DEFAULT true,  -- switched off, never deleted
  PRIMARY KEY (school_id, code),
  CHECK (max_files >= min_files),
  CHECK (counts_toward <> code),
  FOREIGN KEY (school_id, counts_toward) REFERENCES evidence_type (school_id, code)
);

-- Photos and documents: the original file plus everything known about it
ALTER TABLE document DROP CONSTRAINT document_type_check;
ALTER TABLE document DROP CONSTRAINT document_mime_type_check;
ALTER TABLE document ADD  CONSTRAINT document_mime_type_check CHECK (mime_type IN
  ('application/pdf','image/jpeg','image/png','image/webp','image/heic','image/heif'));
ALTER TABLE document DROP CONSTRAINT document_size_bytes_check;
ALTER TABLE document ADD  CONSTRAINT document_size_bytes_check
  CHECK (size_bytes BETWEEN 1 AND 26214400);           -- 25 MB, so phones need not compress
ALTER TABLE document
  ADD COLUMN source       text NOT NULL DEFAULT 'FILE' CHECK (source IN ('CAMERA','FILE')),
  ADD COLUMN taken_at     timestamptz,
  ADD COLUMN reading_id   uuid REFERENCES location_reading,   -- where the phone was
  ADD COLUMN metadata     jsonb NOT NULL DEFAULT '{}',        -- name, EXIF, size, device
  ADD COLUMN replaces_id  uuid REFERENCES document,           -- a retake keeps the old file
  ADD COLUMN caption      text CHECK (length(btrim(caption)) BETWEEN 1 AND 300),
  ADD COLUMN sort_no      smallint NOT NULL DEFAULT 0,        -- order chosen by the family
  ADD COLUMN removed_at   timestamptz;                        -- taken out of the album, file kept
CREATE INDEX document_hash_idx ON document (sha256);

-- 5. One record per check, whoever or whatever made it
CREATE TABLE check_result (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  application_id  uuid NOT NULL REFERENCES application,
  document_id     uuid REFERENCES document,
  check_code      text NOT NULL,                 -- e.g. SKTM_MATCH, HOUSE_OUTSIDE_VALID
  checker         text NOT NULL CHECK (checker IN ('PERSON','RULE','MODEL')),
  checker_version text,
  checked_by      uuid REFERENCES user_account,
  result          text NOT NULL CHECK (result IN ('PASS','FLAG','FAIL')),
  confidence      numeric(4,3) CHECK (confidence BETWEEN 0 AND 1),
  output          jsonb NOT NULL DEFAULT '{}',   -- everything observed, in full
  created_at      timestamptz NOT NULL DEFAULT clock_timestamp(),
  CHECK ((checker = 'PERSON') = (checked_by IS NOT NULL)),
  CHECK ((checker = 'PERSON') = (checker_version IS NULL))
);
CREATE INDEX check_app_idx ON check_result (application_id, check_code, created_at);

-- 6. How far each step is automated, per school
CREATE TABLE step_policy (
  school_id       uuid NOT NULL REFERENCES school,
  step            text NOT NULL CHECK (step IN ('COMPLETENESS','SKTM','HOUSE_PHOTOS',
                  'LOCATION','SURVEY_SELECTION','SURVEY_PLANNING','DECISION_LIST')),
  level           text NOT NULL DEFAULT 'MANUAL' CHECK (level IN ('MANUAL','ASSIST','AUTO')),
  min_confidence  numeric(4,3) NOT NULL DEFAULT 0.950 CHECK (min_confidence BETWEEN 0 AND 1),
  approved_by     uuid REFERENCES user_account,
  changed_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (school_id, step),
  CHECK (level <> 'AUTO' OR step = 'COMPLETENESS' OR approved_by IS NOT NULL)
);

-- 7. Originals never change
CREATE FUNCTION forbid_rewrite() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% keeps originals: add a new row instead', TG_TABLE_NAME;
END $$;
CREATE TRIGGER keep_reading  BEFORE UPDATE OR DELETE ON location_reading
  FOR EACH ROW EXECUTE FUNCTION forbid_rewrite();
CREATE TRIGGER keep_snapshot BEFORE UPDATE OR DELETE ON application_snapshot
  FOR EACH ROW EXECUTE FUNCTION forbid_rewrite();
CREATE TRIGGER keep_check    BEFORE UPDATE OR DELETE ON check_result
  FOR EACH ROW EXECUTE FUNCTION forbid_rewrite();
CREATE TRIGGER keep_document BEFORE DELETE OR UPDATE OF application_id, type, storage_key,
    mime_type, size_bytes, sha256, source, taken_at, reading_id, metadata, uploaded_at
  ON document FOR EACH ROW EXECUTE FUNCTION forbid_rewrite();

-- Captions belong to the person who took the photo: fixed once the form or visit is sent
CREATE FUNCTION guard_caption() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM application a WHERE a.id = OLD.application_id
                 AND a.status = ANY (CASE WHEN OLD.type = 'SURVEY_PHOTO' THEN ARRAY['SURVEY']
                                     ELSE ARRAY['DRAFT','REVISION'] END)) THEN
    RAISE EXCEPTION 'already sent: captions and albums can no longer change';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER keep_caption BEFORE UPDATE OF caption, sort_no, removed_at
  ON document FOR EACH ROW EXECUTE FUNCTION guard_caption();

-- 8. Nothing can be submitted without its evidence and a home position
CREATE FUNCTION guard_submission() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE problem text;
BEGIN
  WITH live AS (          -- photos still in the album, latest take only
    SELECT d.type, count(*) AS files, count(d.caption) AS captions
    FROM document d
    WHERE d.application_id = NEW.id AND d.removed_at IS NULL
      AND NOT EXISTS (SELECT 1 FROM document n WHERE n.replaces_id = d.id)
    GROUP BY d.type
  ), need AS (
    SELECT e AS code FROM aid_period p, unnest(p.required_evidence) e WHERE p.id = NEW.period_id
  )
  SELECT string_agg(coalesce(need.code, l.type), ', ' ORDER BY coalesce(need.code, l.type)) INTO problem
  FROM need FULL JOIN live l ON l.type = need.code
  LEFT JOIN evidence_type t ON t.school_id = NEW.school_id AND t.code = coalesce(need.code, l.type)
  WHERE (need.code IS NOT NULL AND coalesce(l.files, 0) < coalesce(t.min_files, 1))
     OR l.files > t.max_files
     OR t.max_files < (SELECT sum(x.files) FROM live x JOIN evidence_type y
                       ON y.school_id = NEW.school_id AND y.code = x.type
                       WHERE t.code IN (y.code, y.counts_toward))
     OR (t.caption_rule = 'REQUIRED' AND l.captions < l.files);
  IF problem IS NOT NULL THEN
    RAISE EXCEPTION 'evidence is missing, too many or without a caption: %', problem;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM home_location h WHERE h.application_id = NEW.id
                 AND h.source = 'FAMILY' AND h.point IS NOT NULL) THEN
    RAISE EXCEPTION 'missing home position';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM consent c WHERE c.application_id = NEW.id
                 AND c.withdrawn_at IS NULL) THEN
    RAISE EXCEPTION 'missing consent of a parent or guardian';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER submission_guard BEFORE UPDATE OF status ON application
  FOR EACH ROW WHEN (NEW.status = 'SUBMITTED' AND OLD.status <> 'SUBMITTED')
  EXECUTE FUNCTION guard_submission();

-- 9. Hints the system can already give the assessor
CREATE VIEW evidence_hint AS
SELECT d.id AS document_id, d.application_id, d.type,
       round(ST_Distance(r.point, h.point)::numeric)      AS metres_from_home,
       d.source <> 'CAMERA'                               AS not_taken_in_app,
       EXISTS (SELECT 1 FROM document x WHERE x.sha256 = d.sha256
               AND x.application_id <> d.application_id)  AS file_used_elsewhere,
       d.caption, d.sort_no
FROM document d
LEFT JOIN location_reading r ON r.id = d.reading_id
LEFT JOIN home_location h    ON h.application_id = d.application_id AND h.source = 'FAMILY'
WHERE d.removed_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM document n WHERE n.replaces_id = d.id);  -- latest take only

-- +goose StatementEnd
