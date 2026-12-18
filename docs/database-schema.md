# Database schema

Ten scripts create 46 tables, with UUID v4 keys throughout (scripts 1 to 8 make the first 42; script 9 adds four tables and four views; script 10 is River's own tables). Run them in this order on an empty PostgreSQL 16 database with PostGIS installed. The design and its reasons are in [TOGAF architecture](togaf-architecture.md).

## 1. Core

```sql
-- PostgreSQL 16
CREATE EXTENSION IF NOT EXISTS btree_gist;  -- for the no-overlap rule on score bands

-- 1. School, people and roles
CREATE TABLE school (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name        text NOT NULL
);

CREATE TABLE user_account (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  school_id     uuid NOT NULL REFERENCES school,
  login         text NOT NULL,
  password_hash text NOT NULL,
  full_name     text NOT NULL,
  is_active     boolean NOT NULL DEFAULT true,
  UNIQUE (school_id, login),
  UNIQUE (school_id, id)
);

CREATE TABLE user_role (
  user_id  uuid NOT NULL REFERENCES user_account ON DELETE CASCADE,
  role     text NOT NULL CHECK (role IN
           ('APPLICANT','ASSESSOR')),
  PRIMARY KEY (user_id, role)
);

-- The keys of this server's schools. Each key is stored locked; the master key that opens
-- it is never in the database. The Go server locks, unlocks, encrypts and hashes
CREATE TABLE encryption_key (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  school_id      uuid NOT NULL REFERENCES school,
  purpose        text NOT NULL CHECK (purpose IN
                 ('NIK_ENCRYPT','NIK_HASH','KK_HASH','SECOND_FACTOR')),
  version        smallint NOT NULL DEFAULT 1 CHECK (version > 0),
  locked_key     bytea NOT NULL CHECK (octet_length(locked_key) = 60),  -- AES-256-GCM
  master_key_id  text NOT NULL,            -- which master key of this server locked it
  created_at     timestamptz NOT NULL DEFAULT now(),
  retired_at     timestamptz,              -- still opens old values, encrypts no new ones
  UNIQUE (school_id, purpose, version),
  UNIQUE (school_id, id)
);
CREATE UNIQUE INDEX one_key_in_use_idx ON encryption_key (school_id, purpose)
  WHERE retired_at IS NULL;

CREATE TABLE student (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  school_id   uuid NOT NULL REFERENCES school,
  user_id     uuid UNIQUE,
  student_no  text NOT NULL,               -- NIS
  full_name   text NOT NULL,
  birth_date  date NOT NULL,
  class_name  text NOT NULL,
  nik_enc     bytea CHECK (octet_length(nik_enc) = 44),    -- full NIK, encrypted; may be unknown
  nik_key_id  uuid,                        -- the key that opens it
  nik_hmac    bytea CHECK (octet_length(nik_hmac) = 32),   -- keyed hash, to compare and search
  nik_last4   text CHECK (nik_last4 ~ '^[0-9]{4}$'),       -- shown on screen
  UNIQUE (school_id, student_no),
  UNIQUE (school_id, nik_hmac),            -- one person, one student record
  CHECK (num_nulls(nik_enc, nik_key_id, nik_hmac, nik_last4) IN (0, 4)),
  UNIQUE (school_id, id),
  FOREIGN KEY (school_id, nik_key_id) REFERENCES encryption_key (school_id, id),
  FOREIGN KEY (school_id, user_id) REFERENCES user_account (school_id, id)
);

-- 2. Scoring rules (versioned data, not code)
CREATE TABLE rubric (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  school_id        uuid NOT NULL REFERENCES school,
  name             text NOT NULL,
  version          int  NOT NULL CHECK (version > 0),
  status           text NOT NULL DEFAULT 'DRAFT'
                   CHECK (status IN ('DRAFT','ACTIVE','RETIRED')),
  poverty_line     bigint NOT NULL CHECK (poverty_line > 0), -- rupiah per person per month
  survey_threshold numeric(5,2) NOT NULL,
  review_threshold numeric(5,2) NOT NULL,
  CHECK (0 <= review_threshold AND review_threshold < survey_threshold
         AND survey_threshold <= 100),
  UNIQUE (school_id, name, version),
  UNIQUE (school_id, id)
);

CREATE TABLE rubric_criterion (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  rubric_id  uuid NOT NULL REFERENCES rubric ON DELETE CASCADE,
  code       text NOT NULL CHECK (code IN ('INCOME_RATIO','AREA_NEED','DISTANCE','DEPENDENTS',
             'EMPLOYMENT','HOUSING','SOCIAL_AID','PARENT_STATUS')),
  weight     numeric(5,2) NOT NULL CHECK (weight > 0 AND weight <= 100),
  UNIQUE (rubric_id, code)
);

CREATE TABLE criterion_band (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  criterion_id  uuid NOT NULL REFERENCES rubric_criterion ON DELETE CASCADE,
  match_code    text,                      -- category criteria
  value_range   numrange,                  -- numeric criteria
  points        smallint NOT NULL CHECK (points BETWEEN 0 AND 4),
  CHECK (num_nonnulls(match_code, value_range) = 1),
  UNIQUE (criterion_id, match_code),
  EXCLUDE USING gist (criterion_id WITH =, value_range WITH &&)  -- no overlapping bands
);

-- 3. Aid period and application
CREATE TABLE aid_period (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  school_id      uuid NOT NULL REFERENCES school,
  rubric_id      uuid NOT NULL,
  name           text NOT NULL,
  opens_at       timestamptz NOT NULL,
  closes_at      timestamptz NOT NULL,
  quota          int    NOT NULL CHECK (quota > 0),
  CHECK (opens_at < closes_at),
  UNIQUE (school_id, name),
  UNIQUE (school_id, id),
  FOREIGN KEY (school_id, rubric_id) REFERENCES rubric (school_id, id)
);

CREATE TABLE application (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  school_id        uuid NOT NULL,
  period_id        uuid NOT NULL,
  student_id       uuid NOT NULL,
  status           text NOT NULL DEFAULT 'DRAFT' CHECK (status IN
                   ('DRAFT','SUBMITTED','REVISION','VERIFIED','SURVEY',
                    'SURVEYED','DECIDING','APPROVED','REJECTED','WITHDRAWN')),
  round            int NOT NULL DEFAULT 1 CHECK (round > 0),  -- +1 when an assessor reopens it
  housing          text CHECK (housing IN ('RENTED','SHARED','OWNED')),
  parent_status    text CHECK (parent_status IN ('BOTH','ONE','NONE')),
  has_social_aid   boolean,                -- KIP, PKH or KKS
  nik_enc          bytea CHECK (octet_length(nik_enc) = 44),   -- the NIK as filled in, encrypted
  nik_key_id       uuid,
  nik_hmac         bytea CHECK (octet_length(nik_hmac) = 32),  -- finds the same NIK
  nik_last4        text CHECK (nik_last4 ~ '^[0-9]{4}$'),
  family_card_hmac bytea,                  -- keyed hash of the KK number: finds siblings
  submitted_at     timestamptz,
  lock_version     int NOT NULL DEFAULT 0, -- stops two people overwriting each other
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (period_id, student_id),
  CHECK (num_nulls(nik_enc, nik_key_id, nik_hmac, nik_last4) IN (0, 4)),
  FOREIGN KEY (school_id, nik_key_id) REFERENCES encryption_key (school_id, id),
  CHECK (status IN ('DRAFT','WITHDRAWN') OR
         num_nulls(housing, parent_status, has_social_aid, submitted_at) = 0),
  FOREIGN KEY (school_id, period_id)  REFERENCES aid_period (school_id, id),
  FOREIGN KEY (school_id, student_id) REFERENCES student (school_id, id)
);

CREATE TABLE household_member (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  application_id  uuid NOT NULL REFERENCES application ON DELETE CASCADE,
  full_name       text NOT NULL,
  relation        text NOT NULL CHECK (relation IN
                  ('APPLICANT','FATHER','MOTHER','GUARDIAN','SIBLING','OTHER')),
  employment      text NOT NULL CHECK (employment IN
                  ('NONE','INFORMAL','CONTRACT','PERMANENT')),
  monthly_income  bigint  NOT NULL DEFAULT 0 CHECK (monthly_income >= 0),
  in_education    boolean NOT NULL DEFAULT false
);

CREATE TABLE consent (
  application_id  uuid PRIMARY KEY REFERENCES application ON DELETE CASCADE,
  guardian_name   text NOT NULL,
  relation        text NOT NULL,
  text_version    text NOT NULL,
  given_at        timestamptz NOT NULL DEFAULT now(),
  withdrawn_at    timestamptz
);

-- 4. Assessment, survey and decision
CREATE TABLE assessment (
  id                       uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  application_id           uuid NOT NULL REFERENCES application,
  rubric_id                uuid NOT NULL REFERENCES rubric,
  run_no                   int  NOT NULL,
  total_score              numeric(5,2) NOT NULL CHECK (total_score BETWEEN 0 AND 100),
  system_recommendation    text NOT NULL CHECK (system_recommendation IN
                           ('SURVEY','REVIEW','LOW_PRIORITY')),
  scored_at                timestamptz NOT NULL DEFAULT now(),
  assessor_id              uuid REFERENCES user_account,
  assessor_recommendation  text CHECK (assessor_recommendation IN ('SURVEY','REJECT')),
  assessor_reason          text,
  reviewed_at              timestamptz,
  UNIQUE (application_id, run_no),
  CHECK (num_nonnulls(assessor_id, assessor_recommendation, reviewed_at) IN (0, 3)),
  -- going against the system, or rejecting, needs a written reason
  CHECK (assessor_recommendation IS NULL
         OR (assessor_recommendation = 'SURVEY' AND system_recommendation = 'SURVEY')
         OR coalesce(btrim(assessor_reason), '') <> '')
);

CREATE TABLE assessment_score (
  assessment_id   uuid NOT NULL REFERENCES assessment ON DELETE CASCADE,
  criterion_id    uuid NOT NULL REFERENCES rubric_criterion,
  raw_value       text NOT NULL,           -- the exact input that was scored
  points          smallint NOT NULL CHECK (points BETWEEN 0 AND 4),
  weighted_score  numeric(5,2) NOT NULL,
  PRIMARY KEY (assessment_id, criterion_id)
);

CREATE TABLE survey (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  application_id  uuid NOT NULL REFERENCES application,
  round           int  NOT NULL DEFAULT 1,
  surveyor_id     uuid NOT NULL REFERENCES user_account,
  scheduled_for   date NOT NULL,
  visited_at      timestamptz,
  data_matches    boolean,
  findings        text,
  recommendation  text CHECK (recommendation IN ('ELIGIBLE','NOT_ELIGIBLE')),
  UNIQUE (application_id, round),
  CHECK (visited_at IS NULL
         OR num_nulls(data_matches, findings, recommendation) = 0)
);

CREATE TABLE decision (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  application_id  uuid NOT NULL REFERENCES application,
  round           int  NOT NULL DEFAULT 1,
  result          text NOT NULL CHECK (result IN ('APPROVED','REJECTED')),
  reason          text NOT NULL CHECK (btrim(reason) <> ''),
  decided_by      uuid NOT NULL REFERENCES user_account,
  decided_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (application_id, round)
);

-- 5. Evidence: files and history
CREATE TABLE document (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  application_id  uuid NOT NULL REFERENCES application,
  survey_id       uuid REFERENCES survey,
  type            text NOT NULL CHECK (type IN ('SKTM','FAMILY_CARD',
                  'INCOME_PROOF','SOCIAL_AID_CARD','SURVEY_PHOTO','OTHER')),
  storage_key     text NOT NULL UNIQUE,    -- the file itself is in object storage
  mime_type       text NOT NULL CHECK (mime_type IN
                  ('application/pdf','image/jpeg','image/png')),
  size_bytes      int  NOT NULL CHECK (size_bytes BETWEEN 1 AND 5242880),
  sha256          bytea NOT NULL CHECK (octet_length(sha256) = 32),
  review_status   text NOT NULL DEFAULT 'PENDING'
                  CHECK (review_status IN ('PENDING','ACCEPTED','REJECTED')),
  uploaded_by     uuid NOT NULL REFERENCES user_account,
  uploaded_at     timestamptz NOT NULL DEFAULT now(),
  CHECK ((type = 'SURVEY_PHOTO') = (survey_id IS NOT NULL))
);

CREATE TABLE application_event (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  application_id  uuid NOT NULL REFERENCES application,
  action          text NOT NULL CHECK (action IN ('STATUS','EDIT','VIEW','EXPORT')),
  from_status     text,
  to_status       text,
  actor_id        uuid REFERENCES user_account,  -- null = the system
  reason          text,
  occurred_at     timestamptz NOT NULL DEFAULT clock_timestamp(),
  CHECK (action <> 'STATUS' OR to_status IS NOT NULL)
);

-- 6. Indexes for the screens people use
CREATE INDEX application_queue_idx   ON application (period_id, status, submitted_at);
CREATE INDEX application_student_idx ON application (student_id);
CREATE UNIQUE INDEX one_open_application_idx ON application (student_id)
  WHERE status NOT IN ('APPROVED','REJECTED','WITHDRAWN');
CREATE INDEX application_family_idx  ON application (period_id, family_card_hmac);
CREATE INDEX household_app_idx       ON household_member (application_id);
CREATE INDEX document_app_idx        ON document (application_id);
CREATE INDEX event_app_idx           ON application_event (application_id, occurred_at);
CREATE INDEX survey_surveyor_idx     ON survey (surveyor_id, scheduled_for);

-- 7. Two rules the database itself must hold
CREATE FUNCTION forbid_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'application_event is append-only';
END $$;
CREATE TRIGGER event_append_only BEFORE UPDATE OR DELETE ON application_event
  FOR EACH ROW EXECUTE FUNCTION forbid_change();

CREATE FUNCTION guard_rubric() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    IF OLD.status <> 'DRAFT' THEN
      RAISE EXCEPTION 'a used rubric cannot be deleted';
    END IF;
    RETURN OLD;
  END IF;
  IF OLD.status <> 'DRAFT' AND
     (to_jsonb(NEW) - 'status') IS DISTINCT FROM (to_jsonb(OLD) - 'status') THEN
    RAISE EXCEPTION 'an active rubric is frozen: create a new version';
  END IF;
  IF OLD.status <> 'DRAFT' AND NEW.status = 'DRAFT' THEN
    RAISE EXCEPTION 'a rubric cannot return to draft';
  END IF;
  IF OLD.status = 'DRAFT' AND NEW.status = 'ACTIVE' AND
     (SELECT coalesce(sum(weight), 0) FROM rubric_criterion
       WHERE rubric_id = NEW.id) <> 100 THEN
    RAISE EXCEPTION 'criterion weights must add up to 100';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER rubric_guard BEFORE UPDATE OR DELETE ON rubric
  FOR EACH ROW EXECUTE FUNCTION guard_rubric();

CREATE FUNCTION guard_rubric_parts() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE r jsonb; rid uuid;
BEGIN
  FOREACH r IN ARRAY ARRAY[to_jsonb(OLD), to_jsonb(NEW)] LOOP
    CONTINUE WHEN r IS NULL;
    IF TG_TABLE_NAME = 'rubric_criterion' THEN
      rid := (r->>'rubric_id')::uuid;
    ELSE
      SELECT rubric_id INTO rid FROM rubric_criterion
       WHERE id = (r->>'criterion_id')::uuid;
    END IF;
    IF EXISTS (SELECT 1 FROM rubric WHERE id = rid AND status <> 'DRAFT') THEN
      RAISE EXCEPTION 'an active rubric is frozen: create a new version';
    END IF;
  END LOOP;
  RETURN coalesce(NEW, OLD);
END $$;
CREATE TRIGGER criterion_guard BEFORE INSERT OR UPDATE OR DELETE ON rubric_criterion
  FOR EACH ROW EXECUTE FUNCTION guard_rubric_parts();
CREATE TRIGGER band_guard BEFORE INSERT OR UPDATE OR DELETE ON criterion_band
  FOR EACH ROW EXECUTE FUNCTION guard_rubric_parts();
```

## 2. Location

```sql
-- Run after the core script
CREATE EXTENSION IF NOT EXISTS postgis;

ALTER TABLE school ADD COLUMN location geography(Point, 4326);

-- Official regions; code format 99.99.99.9999 (province.regency.district.village)
CREATE TABLE region (
  code         text PRIMARY KEY
               CHECK (code ~ '^\d{2}(\.\d{2}(\.\d{2}(\.\d{4})?)?)?$'),
  parent_code  text REFERENCES region,
  name         text NOT NULL,
  level        text GENERATED ALWAYS AS (CASE length(code)
                 WHEN 2 THEN 'PROVINCE' WHEN 5 THEN 'REGENCY'
                 WHEN 8 THEN 'DISTRICT' ELSE 'VILLAGE' END) STORED,
  boundary     geometry(MultiPolygon, 4326),    -- may be empty or approximate
  CHECK (parent_code IS NOT DISTINCT FROM
         nullif(regexp_replace(code, '\.?\d+$', ''), ''))
);

-- Where the applicant lives: once from the family, once from the surveyor
CREATE TABLE home_location (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  application_id  uuid NOT NULL REFERENCES application ON DELETE CASCADE,
  source          text NOT NULL CHECK (source IN ('FAMILY','SURVEYOR')),
  village_code    text NOT NULL REFERENCES region
                  CHECK (length(village_code) = 13),
  address         text,
  point           geography(Point, 4326),
  accuracy_m      real CHECK (accuracy_m >= 0),
  route_km        numeric(5,1) CHECK (route_km >= 0),  -- staff entry when the road is much longer
  method          text CHECK (method IN ('PHONE_GPS','MAP_PIN')),
  recorded_by     uuid NOT NULL REFERENCES user_account,
  recorded_at     timestamptz NOT NULL DEFAULT now(),
  purged_at       timestamptz,                  -- set when address and point are erased
  UNIQUE (application_id, source),
  CHECK ((point IS NULL) = (method IS NULL)),
  CHECK (purged_at IS NULL OR num_nonnulls(address, point, accuracy_m) = 0),
  CHECK (purged_at IS NOT NULL OR address IS NOT NULL),
  CHECK (purged_at IS NOT NULL OR source = 'FAMILY' OR point IS NOT NULL),
  -- inside Indonesia: also catches swapped latitude and longitude
  CHECK (point IS NULL OR (ST_X(point::geometry) BETWEEN 95 AND 141.1
                       AND ST_Y(point::geometry) BETWEEN -11.1 AND 6.1))
);

CREATE INDEX home_point_idx      ON home_location USING gist (point);
CREATE INDEX home_village_idx    ON home_location (village_code);
CREATE INDEX region_boundary_idx ON region USING gist (boundary);

-- Level of need per area, from 0 (low) to 1 (high); the source is always recorded
CREATE TABLE area_index (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  school_id    uuid NOT NULL REFERENCES school,
  region_code  text NOT NULL REFERENCES region,
  valid_from   date NOT NULL,
  value        numeric(4,3) NOT NULL CHECK (value BETWEEN 0 AND 1),
  source       text NOT NULL CHECK (source IN ('OWN_SURVEYS','OFFICIAL_STATISTICS','MANUAL')),
  sample_size  int,
  note         text,
  UNIQUE (school_id, region_code, valid_from, source)
);

-- Newest value for the village; if there is none, its district, then its regency
CREATE FUNCTION area_need(p_school uuid, p_village text, p_day date) RETURNS numeric
LANGUAGE sql STABLE AS $$
  SELECT value FROM area_index
  WHERE school_id = p_school AND valid_from <= p_day
    AND (p_village = region_code OR p_village LIKE region_code || '.%')
  ORDER BY length(region_code) DESC, valid_from DESC LIMIT 1
$$;

-- Hints for staff; none of them changes a score by itself
CREATE VIEW location_check AS
SELECT a.id AS application_id,
       coalesce(v.route_km, f.route_km,
         round((ST_Distance(coalesce(v.point, f.point), s.location) / 1000)::numeric, 1)
       )                                                            AS km_to_school,
       area_need(a.school_id, coalesce(v.village_code, f.village_code), current_date) AS area_need,
       round(ST_Distance(f.point, v.point)::numeric)                AS pin_gap_m,
       f.accuracy_m > 100                                           AS weak_gps,
       NOT ST_Covers(r.boundary, f.point::geometry)                 AS outside_village
FROM application a
JOIN school s             ON s.id = a.school_id
JOIN home_location f      ON f.application_id = a.id AND f.source = 'FAMILY'
JOIN region r             ON r.code = f.village_code
LEFT JOIN home_location v ON v.application_id = a.id AND v.source = 'SURVEYOR';

-- Totals for the map; villages with fewer than 5 applications lose their numbers
CREATE VIEW village_summary AS
SELECT a.school_id, a.period_id, coalesce(v.village_code, f.village_code) AS village_code,
       count(*) >= 5 AS is_shown,
       CASE WHEN count(*) >= 5 THEN count(*) END AS applications,
       CASE WHEN count(*) >= 5
            THEN count(*) FILTER (WHERE a.status = 'APPROVED') END AS approved
FROM application a
JOIN home_location f      ON f.application_id = a.id AND f.source = 'FAMILY'
LEFT JOIN home_location v ON v.application_id = a.id AND v.source = 'SURVEYOR'
WHERE a.status NOT IN ('DRAFT','WITHDRAWN')
GROUP BY a.school_id, a.period_id, coalesce(v.village_code, f.village_code);
```

## 3. History and suggestions

```sql
-- Run after the core and location scripts

-- 1. Small additions to the core tables
ALTER TABLE application ADD UNIQUE (school_id, id);
ALTER TABLE survey ADD COLUMN selected_by text NOT NULL DEFAULT 'RECOMMENDED'
  CHECK (selected_by IN ('RECOMMENDED','RANDOM_CHECK'));
ALTER TABLE rubric ADD COLUMN origin text NOT NULL DEFAULT 'MANUAL'
  CHECK (origin IN ('MANUAL','HISTORY'));    -- HISTORY = weights proposed from past cases

-- 2. Importing past years from Excel
CREATE TABLE import_batch (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  school_id     uuid NOT NULL REFERENCES school,
  period_name   text NOT NULL,
  period_start  date NOT NULL,
  poverty_line  bigint NOT NULL CHECK (poverty_line > 0),  -- the line in force that year
  file_name     text NOT NULL,
  file_sha256   bytea NOT NULL CHECK (octet_length(file_sha256) = 32),
  imported_by   uuid NOT NULL REFERENCES user_account,
  imported_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (school_id, file_sha256)            -- the same file cannot be loaded twice
);

CREATE TABLE import_row (
  batch_id  uuid NOT NULL REFERENCES import_batch ON DELETE CASCADE,
  row_no    int  NOT NULL,
  raw       jsonb,                           -- original cells; cleared after approval
  status    text NOT NULL DEFAULT 'PENDING'
            CHECK (status IN ('PENDING','ACCEPTED','REJECTED')),
  issue     text,
  PRIMARY KEY (batch_id, row_no),
  CHECK (status <> 'REJECTED' OR issue IS NOT NULL),
  CHECK (status = 'ACCEPTED' OR raw IS NOT NULL)
);

-- 3. One de-identified row per case: what was known when it was scored
CREATE TABLE case_feature (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  school_id          uuid NOT NULL REFERENCES school,
  application_id     uuid UNIQUE,            -- set for cases from this system
  batch_id           uuid,                   -- set for imported cases
  row_no             int,
  period_start       date   NOT NULL,
  poverty_line       bigint NOT NULL CHECK (poverty_line > 0),
  income_per_person  bigint CHECK (income_per_person >= 0),  -- parents' income / household size
  area_need          numeric(4,3) CHECK (area_need BETWEEN 0 AND 1),  -- recorded even when not scored
  distance_km        numeric(5,1) CHECK (distance_km >= 0),
  distance_estimated boolean NOT NULL DEFAULT false,  -- true = measured from the village centre
  dependents         smallint CHECK (dependents >= 0),
  employment         text CHECK (employment IN ('NONE','INFORMAL','CONTRACT','PERMANENT')),
  housing            text CHECK (housing IN ('RENTED','SHARED','OWNED')),
  has_social_aid     boolean,
  parent_status      text CHECK (parent_status IN ('BOTH','ONE','NONE')),
  district_code      text REFERENCES region
                     CHECK (length(district_code) = 8),  -- for analysis only, never for similarity
  income_ratio       numeric GENERATED ALWAYS AS
                     (income_per_person::numeric / poverty_line) STORED,
  is_complete        boolean GENERATED ALWAYS AS
                     (income_per_person IS NOT NULL AND dependents IS NOT NULL
                      AND employment IS NOT NULL AND housing IS NOT NULL
                      AND has_social_aid IS NOT NULL AND parent_status IS NOT NULL) STORED,
  UNIQUE (batch_id, row_no),
  CHECK (num_nonnulls(batch_id, row_no) IN (0, 2)),
  CHECK (application_id IS NULL OR batch_id IS NULL),
  FOREIGN KEY (batch_id, row_no) REFERENCES import_row (batch_id, row_no),
  FOREIGN KEY (school_id, application_id) REFERENCES application (school_id, id)
    ON DELETE SET NULL (application_id)      -- the case outlives the personal record
);

-- 4. What turned out to be true; arrives later than the features
CREATE TABLE case_outcome (
  case_id        uuid PRIMARY KEY REFERENCES case_feature ON DELETE CASCADE,
  survey_result  text CHECK (survey_result IN ('ELIGIBLE','NOT_ELIGIBLE')),
  selected_by    text NOT NULL DEFAULT 'RECOMMENDED'
                 CHECK (selected_by IN ('RECOMMENDED','RANDOM_CHECK')),
  final_result   text CHECK (final_result IN ('APPROVED','REJECTED')),
  recorded_at    timestamptz NOT NULL DEFAULT now(),
  CHECK (num_nonnulls(survey_result, final_result) > 0)
);

-- 5. The method in use, and what it suggested
CREATE TABLE suggestion_model (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  school_id       uuid NOT NULL REFERENCES school,
  version         int  NOT NULL CHECK (version > 0),
  rubric_id       uuid NOT NULL,             -- its points and weights measure similarity
  neighbours      smallint NOT NULL DEFAULT 20 CHECK (neighbours BETWEEN 5 AND 100),
  max_distance    numeric(5,2) NOT NULL DEFAULT 25,
  cases_until     date NOT NULL,             -- only periods before this date are used
  case_count      int  NOT NULL CHECK (case_count >= 0),
  eligible_count  int  NOT NULL CHECK (eligible_count BETWEEN 0 AND case_count),
  metrics         jsonb NOT NULL DEFAULT '{}',
  status          text NOT NULL DEFAULT 'DRAFT'
                  CHECK (status IN ('DRAFT','SHADOW','ACTIVE','RETIRED')),
  approved_by     uuid REFERENCES user_account,
  UNIQUE (school_id, version),
  CHECK (status <> 'ACTIVE' OR approved_by IS NOT NULL),
  FOREIGN KEY (school_id, rubric_id) REFERENCES rubric (school_id, id)
);
CREATE UNIQUE INDEX one_active_model_idx ON suggestion_model (school_id)
  WHERE status = 'ACTIVE';

CREATE TABLE suggestion (
  assessment_id    uuid NOT NULL REFERENCES assessment ON DELETE CASCADE,
  model_id         uuid NOT NULL REFERENCES suggestion_model,
  similar_count    smallint NOT NULL CHECK (similar_count >= 0),
  eligible_count   smallint NOT NULL CHECK (eligible_count BETWEEN 0 AND similar_count),
  suggested        text NOT NULL CHECK (suggested IN
                   ('SURVEY','REVIEW','LOW_PRIORITY','NOT_ENOUGH_CASES')),
  shown            boolean NOT NULL,         -- false while the model runs in shadow
  created_at       timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (assessment_id, model_id)
);

CREATE INDEX case_feature_period_idx ON case_feature (school_id, period_start);

-- 6. Features are frozen once written
CREATE FUNCTION forbid_feature_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'case features are frozen once written';
END $$;
CREATE TRIGGER case_feature_frozen
  BEFORE UPDATE OF school_id, period_start, poverty_line, income_per_person,
    area_need, distance_km, distance_estimated, dependents, employment, housing, has_social_aid, parent_status, district_code
  ON case_feature
  FOR EACH ROW EXECUTE FUNCTION forbid_feature_change();

-- 7. Points per criterion for every complete case, under a chosen rubric
CREATE FUNCTION case_points(p_rubric uuid)
RETURNS TABLE (case_id uuid, code text, weight numeric, points smallint)
LANGUAGE sql STABLE AS $$
  SELECT f.id, c.code, c.weight, b.points
  FROM rubric r
  JOIN case_feature f     ON f.school_id = r.school_id AND f.is_complete
  JOIN rubric_criterion c ON c.rubric_id = r.id
  JOIN criterion_band b   ON b.criterion_id = c.id
   AND CASE c.code
         WHEN 'INCOME_RATIO'  THEN b.value_range @> f.income_ratio
         WHEN 'AREA_NEED'     THEN b.value_range @> f.area_need
         WHEN 'DISTANCE'      THEN b.value_range @> f.distance_km
         WHEN 'DEPENDENTS'    THEN b.value_range @> f.dependents::numeric
         WHEN 'EMPLOYMENT'    THEN b.match_code = f.employment
         WHEN 'HOUSING'       THEN b.match_code = f.housing
         WHEN 'SOCIAL_AID'    THEN b.match_code = CASE WHEN f.has_social_aid THEN 'YES' ELSE 'NO' END
         WHEN 'PARENT_STATUS' THEN b.match_code = f.parent_status
       END
  WHERE r.id = p_rubric
$$;

-- 8. The closest earlier cases that had a home survey (distance 0 = same points)
CREATE FUNCTION similar_cases(p_case uuid, p_rubric uuid, p_limit int DEFAULT 20)
RETURNS TABLE (case_id uuid, distance numeric, survey_result text)
LANGUAGE sql STABLE AS $$
  WITH pts AS MATERIALIZED (SELECT * FROM case_points(p_rubric))
  SELECT o.case_id, sum(a.weight * abs(a.points - b.points) / 4.0), o.survey_result
  FROM pts a
  JOIN pts b          ON b.code = a.code AND b.case_id <> a.case_id
  JOIN case_outcome o ON o.case_id = b.case_id AND o.survey_result IS NOT NULL
  JOIN case_feature past ON past.id = b.case_id
  JOIN case_feature cur  ON cur.id = a.case_id AND past.period_start < cur.period_start
  WHERE a.case_id = p_case
  GROUP BY o.case_id, o.survey_result, past.period_start
  ORDER BY 2, past.period_start DESC, o.case_id
  LIMIT p_limit
$$;
```

## 4. Formula changes and score overrides

```sql
-- Run after the history script

-- 1. Adjusting the formula: a draft rubric is edited, previewed, then approved
ALTER TABLE rubric ADD COLUMN change_note text;
ALTER TABLE rubric ADD COLUMN approved_by uuid REFERENCES user_account;
ALTER TABLE rubric ADD CHECK (status = 'DRAFT' OR approved_by IS NOT NULL);

-- A period may switch formula only until its first decision
CREATE FUNCTION guard_period_rubric() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.rubric_id <> OLD.rubric_id AND EXISTS (
       SELECT 1 FROM decision d JOIN application a ON a.id = d.application_id
       WHERE a.period_id = OLD.id) THEN
    RAISE EXCEPTION 'decisions have started: the formula of this period is fixed';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER period_rubric_guard BEFORE UPDATE OF rubric_id ON aid_period
  FOR EACH ROW EXECUTE FUNCTION guard_period_rubric();

-- 2. Overriding the score of one student
CREATE TABLE score_override (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  assessment_id  uuid NOT NULL REFERENCES assessment,
  criterion_id   uuid REFERENCES rubric_criterion,     -- null = override the total
  new_points     smallint     CHECK (new_points BETWEEN 0 AND 4),
  new_total      numeric(5,2) CHECK (new_total BETWEEN 0 AND 100),
  reason         text NOT NULL CHECK (length(btrim(reason)) >= 10),
  made_by        uuid NOT NULL REFERENCES user_account,
  made_at        timestamptz NOT NULL DEFAULT now(),
  approved_by    uuid REFERENCES user_account,
  approved_at    timestamptz,
  revoked_at     timestamptz,
  CHECK ((criterion_id IS NULL) = (new_points IS NULL)),
  CHECK ((criterion_id IS NULL) = (new_total IS NOT NULL)),
  CHECK (num_nonnulls(approved_by, approved_at) IN (0, 2))
);
CREATE UNIQUE INDEX one_live_override_idx
  ON score_override (assessment_id, criterion_id) NULLS NOT DISTINCT
  WHERE revoked_at IS NULL;

CREATE FUNCTION guard_override() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'overrides are revoked, not deleted';
  END IF;
  IF TG_OP = 'UPDATE' AND (to_jsonb(NEW) - '{approved_by,approved_at,revoked_at}'::text[])
       IS DISTINCT FROM (to_jsonb(OLD) - '{approved_by,approved_at,revoked_at}'::text[]) THEN
    RAISE EXCEPTION 'an override cannot be rewritten: revoke it and make a new one';
  END IF;
  IF EXISTS (SELECT 1 FROM assessment s JOIN application a ON a.id = s.application_id
             JOIN decision d ON d.application_id = a.id AND d.round = a.round
             WHERE s.id = NEW.assessment_id) THEN
    RAISE EXCEPTION 'this application is already decided';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER override_guard BEFORE INSERT OR UPDATE OR DELETE ON score_override
  FOR EACH ROW EXECUTE FUNCTION guard_override();

-- 3. The score used for ranking; the calculated score always stays visible beside it
CREATE VIEW effective_score AS
WITH calc AS (
  SELECT s.id, s.application_id, s.run_no, s.rubric_id, s.total_score AS system_score,
         coalesce(max(t.new_total),
                  round(sum(c.weight * coalesce(o.new_points, p.points) / 4.0), 2)) AS final_score,
         count(o.id) + count(DISTINCT t.id) > 0 AS is_overridden
  FROM assessment s
  JOIN assessment_score p ON p.assessment_id = s.id
  JOIN rubric_criterion c ON c.id = p.criterion_id
  LEFT JOIN score_override o ON o.assessment_id = s.id AND o.criterion_id = p.criterion_id
                            AND o.approved_at IS NOT NULL AND o.revoked_at IS NULL
  LEFT JOIN score_override t ON t.assessment_id = s.id AND t.criterion_id IS NULL
                            AND t.approved_at IS NOT NULL AND t.revoked_at IS NULL
  GROUP BY s.id, s.application_id, s.run_no, s.rubric_id, s.total_score
)
SELECT DISTINCT ON (k.application_id)
       k.application_id, k.id AS assessment_id, k.system_score, k.final_score, k.is_overridden,
       CASE WHEN k.final_score >= r.survey_threshold THEN 'SURVEY'
            WHEN k.final_score >= r.review_threshold THEN 'REVIEW'
            ELSE 'LOW_PRIORITY' END AS final_recommendation
FROM calc k JOIN rubric r ON r.id = k.rubric_id
ORDER BY k.application_id, k.run_no DESC;                -- latest scoring run only
```

## 5. Evidence and automation

```sql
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
```

## 6. Approval workflow

```sql
-- Run after the evidence script

-- 1. Who approves what: each school sets its own steps, in versions
CREATE TABLE approval_workflow (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  school_id  uuid NOT NULL REFERENCES school,
  action     text NOT NULL CHECK (action IN
             ('DECISION','SCORE_OVERRIDE','FORMULA','REOPEN')),
  version    int  NOT NULL CHECK (version > 0),
  is_active  boolean NOT NULL DEFAULT false,
  UNIQUE (school_id, action, version)
);
CREATE UNIQUE INDEX one_active_workflow_idx ON approval_workflow (school_id, action)
  WHERE is_active;

CREATE TABLE approval_step (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workflow_id    uuid NOT NULL REFERENCES approval_workflow,
  step_no        int  NOT NULL CHECK (step_no > 0),
  name           text NOT NULL,
  min_approvals  int  NOT NULL DEFAULT 1 CHECK (min_approvals > 0),
  allow_own      boolean NOT NULL DEFAULT false,   -- may the proposer approve it?
  UNIQUE (workflow_id, step_no)
);

CREATE TABLE approval_step_user (
  step_id  uuid NOT NULL REFERENCES approval_step,
  user_id  uuid NOT NULL REFERENCES user_account,
  PRIMARY KEY (step_id, user_id)
);

-- 2. One proposal, and the answers to it
CREATE TABLE approval_request (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  school_id       uuid NOT NULL REFERENCES school,
  workflow_id     uuid NOT NULL REFERENCES approval_workflow,
  action          text NOT NULL,
  application_id  uuid REFERENCES application,     -- DECISION and REOPEN
  round           int,
  override_id     uuid REFERENCES score_override,  -- SCORE_OVERRIDE
  rubric_id       uuid REFERENCES rubric,          -- FORMULA
  proposal        text NOT NULL CHECK (proposal IN ('APPROVED','REJECTED','CHANGE')),
  reason          text NOT NULL CHECK (btrim(reason) <> ''),
  requested_by    uuid NOT NULL REFERENCES user_account,
  status          text NOT NULL DEFAULT 'OPEN'
                  CHECK (status IN ('OPEN','AGREED','RETURNED','CANCELLED')),
  current_step    int  NOT NULL DEFAULT 1,
  created_at      timestamptz NOT NULL DEFAULT now(),
  closed_at       timestamptz,
  CHECK (CASE WHEN action IN ('DECISION','REOPEN')
              THEN application_id IS NOT NULL AND round IS NOT NULL
              WHEN action = 'SCORE_OVERRIDE' THEN override_id IS NOT NULL
              ELSE rubric_id IS NOT NULL END),
  CHECK ((action = 'DECISION') = (proposal <> 'CHANGE'))
);
CREATE UNIQUE INDEX one_open_request_idx
  ON approval_request (action, application_id, override_id, rubric_id) NULLS NOT DISTINCT
  WHERE status = 'OPEN';

CREATE TABLE approval_vote (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  request_id  uuid NOT NULL REFERENCES approval_request,
  step_no     int,
  user_id     uuid NOT NULL REFERENCES user_account,
  vote        text NOT NULL CHECK (vote IN ('AGREE','RETURN','CANCEL')),
  note        text,
  voted_at    timestamptz NOT NULL DEFAULT clock_timestamp(),
  UNIQUE (request_id, step_no, user_id),
  CHECK (vote <> 'RETURN' OR coalesce(btrim(note), '') <> '')
);

-- 3. The database runs the workflow, so no screen can skip a step.
--    The role aid_import, used only to load a moved school, is exempt.
CREATE ROLE aid_import NOLOGIN;

CREATE FUNCTION open_request() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  SELECT w.id INTO NEW.workflow_id FROM approval_workflow w
  WHERE w.school_id = NEW.school_id AND w.action = NEW.action AND w.is_active;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'no active workflow for %', NEW.action;
  END IF;
  IF NEW.application_id IS NOT NULL THEN
    SELECT a.round INTO NEW.round FROM application a WHERE a.id = NEW.application_id;
  END IF;
  NEW.status := 'OPEN'; NEW.current_step := 1; NEW.closed_at := NULL;
  RETURN NEW;
END $$;
CREATE TRIGGER request_open BEFORE INSERT ON approval_request FOR EACH ROW
  WHEN (current_user <> 'aid_import') EXECUTE FUNCTION open_request();

CREATE FUNCTION apply_vote() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE r approval_request; s approval_step; agreed int;
BEGIN
  SELECT * INTO r FROM approval_request WHERE id = NEW.request_id FOR UPDATE;
  IF r.status <> 'OPEN' THEN
    RAISE EXCEPTION 'this request is already closed';
  END IF;
  IF NEW.vote = 'CANCEL' THEN
    IF NEW.user_id <> r.requested_by THEN
      RAISE EXCEPTION 'only the proposer can cancel';
    END IF;
    UPDATE approval_request SET status = 'CANCELLED', closed_at = now() WHERE id = r.id;
    RETURN NEW;
  END IF;
  SELECT * INTO s FROM approval_step
  WHERE workflow_id = r.workflow_id AND step_no = r.current_step;
  IF NOT EXISTS (SELECT 1 FROM approval_step_user
                 WHERE step_id = s.id AND user_id = NEW.user_id) THEN
    RAISE EXCEPTION 'this user is not an approver for this step';
  END IF;
  IF NEW.user_id = r.requested_by AND NOT s.allow_own THEN
    RAISE EXCEPTION 'proposers cannot approve their own request';
  END IF;
  NEW.step_no := s.step_no;
  IF NEW.vote = 'RETURN' THEN
    UPDATE approval_request SET status = 'RETURNED', closed_at = now() WHERE id = r.id;
    RETURN NEW;
  END IF;
  SELECT count(*) + 1 INTO agreed FROM approval_vote
  WHERE request_id = r.id AND step_no = s.step_no AND vote = 'AGREE'
    AND user_id <> NEW.user_id;
  IF agreed >= s.min_approvals THEN
    IF EXISTS (SELECT 1 FROM approval_step
               WHERE workflow_id = r.workflow_id AND step_no = r.current_step + 1) THEN
      UPDATE approval_request SET current_step = current_step + 1 WHERE id = r.id;
    ELSE
      UPDATE approval_request SET status = 'AGREED', closed_at = now() WHERE id = r.id;
    END IF;
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER vote_apply BEFORE INSERT ON approval_vote FOR EACH ROW
  WHEN (current_user <> 'aid_import') EXECUTE FUNCTION apply_vote();

-- A workflow that has been used is never edited; a change is a new version
CREATE FUNCTION guard_workflow() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE r jsonb; w uuid;
BEGIN
  r := coalesce(to_jsonb(NEW), to_jsonb(OLD));
  IF TG_TABLE_NAME = 'approval_step' THEN
    w := (r->>'workflow_id')::uuid;
  ELSE
    SELECT workflow_id INTO w FROM approval_step WHERE id = (r->>'step_id')::uuid;
  END IF;
  IF EXISTS (SELECT 1 FROM approval_request WHERE workflow_id = w) THEN
    RAISE EXCEPTION 'this workflow has been used: create a new version';
  END IF;
  RETURN coalesce(NEW, OLD);
END $$;
CREATE TRIGGER step_guard BEFORE INSERT OR UPDATE OR DELETE ON approval_step FOR EACH ROW
  WHEN (current_user <> 'aid_import') EXECUTE FUNCTION guard_workflow();
CREATE TRIGGER step_user_guard BEFORE INSERT OR UPDATE OR DELETE ON approval_step_user
  FOR EACH ROW WHEN (current_user <> 'aid_import') EXECUTE FUNCTION guard_workflow();

-- 4. Nothing takes effect without an agreed request
CREATE FUNCTION need_agreement() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE ok boolean;
BEGIN
  IF TG_TABLE_NAME = 'decision' THEN
    ok := EXISTS (SELECT 1 FROM approval_request q JOIN application a ON a.id = q.application_id
                  WHERE q.application_id = NEW.application_id AND q.action = 'DECISION'
                    AND q.status = 'AGREED' AND q.proposal = NEW.result
                    AND q.round = NEW.round AND a.round = NEW.round);
  ELSIF TG_TABLE_NAME = 'score_override' THEN
    ok := EXISTS (SELECT 1 FROM approval_request WHERE override_id = NEW.id AND status = 'AGREED');
  ELSIF TG_TABLE_NAME = 'rubric' THEN
    ok := EXISTS (SELECT 1 FROM approval_request WHERE rubric_id = NEW.id AND status = 'AGREED');
  ELSE                                            -- application being reopened
    ok := NEW.round = OLD.round + 1 AND NEW.status = 'REVISION'
          AND EXISTS (SELECT 1 FROM approval_request WHERE application_id = NEW.id
                      AND action = 'REOPEN' AND status = 'AGREED' AND round = OLD.round);
  END IF;
  IF NOT ok THEN
    RAISE EXCEPTION 'not approved by the workflow yet';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER decision_agreed BEFORE INSERT ON decision FOR EACH ROW
  WHEN (current_user <> 'aid_import') EXECUTE FUNCTION need_agreement();
CREATE TRIGGER override_agreed BEFORE INSERT OR UPDATE OF approved_at ON score_override
  FOR EACH ROW WHEN (NEW.approved_at IS NOT NULL AND current_user <> 'aid_import')
  EXECUTE FUNCTION need_agreement();
CREATE TRIGGER rubric_agreed BEFORE UPDATE OF status ON rubric FOR EACH ROW
  WHEN (OLD.status = 'DRAFT' AND NEW.status = 'ACTIVE' AND current_user <> 'aid_import')
  EXECUTE FUNCTION need_agreement();
CREATE TRIGGER reopen_agreed BEFORE UPDATE OF status, round ON application FOR EACH ROW
  WHEN ((OLD.status IN ('APPROVED','REJECTED') OR NEW.round <> OLD.round)
        AND (NEW.status, NEW.round) IS DISTINCT FROM (OLD.status, OLD.round))
  EXECUTE FUNCTION need_agreement();

-- 5. A final status always matches a decision of the same round
CREATE FUNCTION need_decision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM decision d WHERE d.application_id = NEW.id
                 AND d.round = NEW.round AND d.result = NEW.status) THEN
    RAISE EXCEPTION 'no decision recorded for this result';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER final_needs_decision BEFORE UPDATE OF status ON application FOR EACH ROW
  WHEN (NEW.status IN ('APPROVED','REJECTED') AND OLD.status <> NEW.status)
  EXECUTE FUNCTION need_decision();

-- 6. Each aid period says whether a home visit is needed before aid is granted
ALTER TABLE aid_period ADD COLUMN survey_rule text NOT NULL DEFAULT 'REQUIRED'
  CHECK (survey_rule IN ('REQUIRED','OPTIONAL','NONE'));

CREATE FUNCTION need_survey() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM application a JOIN aid_period p ON p.id = a.period_id
             WHERE a.id = NEW.application_id AND p.survey_rule = 'REQUIRED'
               AND NOT EXISTS (SELECT 1 FROM survey s WHERE s.application_id = a.id
                               AND s.round = a.round AND s.visited_at IS NOT NULL)) THEN
    RAISE EXCEPTION 'this aid period needs a home visit before approval';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER approval_needs_survey BEFORE INSERT ON approval_request FOR EACH ROW
  WHEN (NEW.action = 'DECISION' AND NEW.proposal = 'APPROVED' AND current_user <> 'aid_import')
  EXECUTE FUNCTION need_survey();

CREATE FUNCTION guard_survey_rule() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM decision d JOIN application a ON a.id = d.application_id
             WHERE a.period_id = OLD.id) THEN
    RAISE EXCEPTION 'decisions have started: the survey rule of this period is fixed';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER survey_rule_guard BEFORE UPDATE OF survey_rule ON aid_period FOR EACH ROW
  WHEN (NEW.survey_rule <> OLD.survey_rule) EXECUTE FUNCTION guard_survey_rule();

-- 7. The same household keeps one random id over the years, also after the card hash is erased
ALTER TABLE application  ADD COLUMN household_id uuid;
ALTER TABLE case_feature ADD COLUMN household_id uuid;
CREATE INDEX application_household_idx ON application (school_id, household_id);
CREATE INDEX application_card_idx      ON application (school_id, family_card_hmac);

CREATE FUNCTION set_household() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  SELECT a.household_id INTO NEW.household_id FROM application a
  WHERE a.school_id = NEW.school_id AND a.id <> NEW.id
    AND (a.family_card_hmac = NEW.family_card_hmac OR a.student_id = NEW.student_id)
  ORDER BY (a.family_card_hmac IS NOT DISTINCT FROM NEW.family_card_hmac) DESC, a.created_at DESC
  LIMIT 1;
  NEW.household_id := coalesce(NEW.household_id, gen_random_uuid());
  RETURN NEW;
END $$;
CREATE TRIGGER household_link BEFORE INSERT OR UPDATE OF family_card_hmac ON application
  FOR EACH ROW WHEN (current_user <> 'aid_import') EXECUTE FUNCTION set_household();

CREATE FUNCTION copy_household() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  SELECT a.household_id INTO NEW.household_id FROM application a WHERE a.id = NEW.application_id;
  RETURN NEW;
END $$;
CREATE TRIGGER case_household BEFORE INSERT ON case_feature FOR EACH ROW
  WHEN (NEW.application_id IS NOT NULL AND current_user <> 'aid_import')
  EXECUTE FUNCTION copy_household();

-- 8. The results page. Excel files are made from this view only, so nothing undecided leaves
CREATE VIEW result_list AS
SELECT a.school_id, a.period_id, p.name AS period, a.id AS application_id,
       t.student_no, t.full_name, t.class_name, d.result, d.reason, d.decided_at
FROM application a
JOIN decision d   ON d.application_id = a.id AND d.round = a.round AND d.result = a.status
JOIN aid_period p ON p.id = a.period_id
JOIN student t    ON t.id = a.student_id;

-- 9. The home visit form: the school's own questions, filled in on the site or in Excel
CREATE TABLE survey_question (
  school_id    uuid NOT NULL REFERENCES school,
  code         text NOT NULL CHECK (code ~ '^[A-Z][A-Z0-9_]{1,39}$'),
  label        text NOT NULL,                  -- shown on the site and as the Excel column
  kind         text NOT NULL CHECK (kind IN ('YES_NO','CHOICE','NUMBER','TEXT')),
  options      text[] NOT NULL DEFAULT '{}',   -- for CHOICE
  is_required  boolean NOT NULL DEFAULT true,
  sort_no      smallint NOT NULL DEFAULT 0,
  is_active    boolean NOT NULL DEFAULT true,  -- switched off, never deleted
  PRIMARY KEY (school_id, code),
  CHECK ((kind = 'CHOICE') = (cardinality(options) > 0))
);
ALTER TABLE survey
  ADD COLUMN answers      jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(answers) = 'object'),
  ADD COLUMN filled_in    text  NOT NULL DEFAULT 'SITE' CHECK (filled_in IN ('SITE','EXCEL')),
  ADD COLUMN checked_by   uuid REFERENCES user_account,   -- who looked at the Excel row in the preview
  ADD COLUMN checked_at   timestamptz,
  ADD CONSTRAINT excel_is_checked
    CHECK (filled_in = 'SITE' OR num_nulls(checked_by, checked_at) = 0);

-- The same check for both ways of filling in, when the visit is recorded
CREATE FUNCTION check_answers() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE problem text;
BEGIN
  SELECT string_agg(q.label, ', ' ORDER BY q.sort_no) INTO problem
  FROM survey_question q, LATERAL (SELECT NEW.answers -> q.code AS v) a
  WHERE q.school_id = NEW.school_id AND q.is_active AND CASE
    WHEN a.v IS NULL OR a.v IN ('null', '""') THEN q.is_required
    WHEN q.kind = 'YES_NO' THEN jsonb_typeof(a.v) <> 'boolean'
    WHEN q.kind = 'NUMBER' THEN jsonb_typeof(a.v) <> 'number'
    WHEN q.kind = 'CHOICE' THEN NOT (a.v #>> '{}') = ANY (q.options)
    ELSE jsonb_typeof(a.v) <> 'string' END;
  IF problem IS NOT NULL THEN
    RAISE EXCEPTION 'survey answers missing or not allowed: %', problem;
  END IF;
  SELECT string_agg(k, ', ') INTO problem FROM jsonb_object_keys(NEW.answers) k
  WHERE NOT EXISTS (SELECT 1 FROM survey_question q WHERE q.school_id = NEW.school_id AND q.code = k);
  IF problem IS NOT NULL THEN
    RAISE EXCEPTION 'unknown survey questions: %', problem;
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER survey_answers BEFORE INSERT OR UPDATE OF answers, visited_at ON survey
  FOR EACH ROW WHEN (NEW.visited_at IS NOT NULL AND current_user <> 'aid_import')
  EXECUTE FUNCTION check_answers();

-- An Excel file never overwrites a recorded visit; corrections are made on the site, until the decision
CREATE FUNCTION keep_visit() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.filled_in = 'EXCEL' THEN
    RAISE EXCEPTION 'this visit is already recorded: correct it on the site';
  END IF;
  IF EXISTS (SELECT 1 FROM decision d WHERE d.application_id = OLD.application_id
             AND d.round = OLD.round) THEN
    RAISE EXCEPTION 'this application is already decided';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER survey_kept BEFORE UPDATE OF answers, visited_at, data_matches, findings,
    recommendation, filled_in ON survey
  FOR EACH ROW WHEN (OLD.visited_at IS NOT NULL) EXECUTE FUNCTION keep_visit();

-- 10. One NIK, one sent application per period. Two sent at the same moment: one is refused
CREATE UNIQUE INDEX one_nik_per_period_idx ON application (school_id, period_id, nik_hmac)
  WHERE status NOT IN ('DRAFT', 'WITHDRAWN');
CREATE INDEX application_nik_idx ON application (school_id, nik_hmac);

-- 11. Who is the applicant? Each clue beside the others; a person decides
CREATE VIEW identity_match AS
SELECT a.school_id, a.id AS application_id, t.student_no,
       (SELECT lower(btrim(h.full_name)) = lower(btrim(t.full_name)) FROM household_member h
        WHERE h.application_id = a.id AND h.relation = 'APPLICANT' LIMIT 1) AS same_name,
       a.nik_hmac = t.nik_hmac          AS same_nik,        -- null: one of the two is not known
       a.nik_last4,
       EXISTS (SELECT 1 FROM student x WHERE x.school_id = a.school_id
               AND x.nik_hmac = a.nik_hmac AND x.id <> a.student_id)
       OR EXISTS (SELECT 1 FROM application x WHERE x.school_id = a.school_id
               AND x.nik_hmac = a.nik_hmac AND x.student_id <> a.student_id)
                                        AS nik_used_by_another_student
FROM application a
JOIN student t ON t.school_id = a.school_id AND t.id = a.student_id;
```

## 7. Many schools and first-time registration

```sql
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
```

## 8. Analytics views

```sql
-- Run last
CREATE SCHEMA analytics;

-- Every view is limited to the current school

-- Cases for learning and reports: no names, no addresses, no exact homes
CREATE VIEW analytics.case_data AS
SELECT f.id AS case_id, f.school_id, f.period_start, f.district_code,
       f.income_ratio, f.area_need, f.distance_km, f.distance_estimated, f.dependents, f.employment, f.housing,
       f.has_social_aid, f.parent_status, f.is_complete,
       o.survey_result, o.selected_by, o.final_result
FROM case_feature f
LEFT JOIN case_outcome o ON o.case_id = f.id
WHERE f.school_id = current_school();

CREATE VIEW analytics.village_summary AS
SELECT * FROM public.village_summary
WHERE is_shown AND school_id = current_school();

-- Where surveyed families were found eligible; small villages are hidden
CREATE VIEW analytics.area_need AS
SELECT a.school_id, l.village_code, count(*) AS surveyed,
       round(avg((s.recommendation = 'ELIGIBLE')::int), 2) AS share_eligible
FROM survey s
JOIN application a   ON a.id = s.application_id
JOIN home_location l ON l.application_id = a.id AND l.source = 'FAMILY'
WHERE s.recommendation IS NOT NULL AND a.school_id = current_school()
GROUP BY a.school_id, l.village_code
HAVING count(*) >= 5;

-- Did aid reach the right students? Visits show who got it wrongly and who was missed
CREATE VIEW analytics.targeting AS
SELECT a.school_id, a.period_id,
       count(*) FILTER (WHERE a.status = 'APPROVED')                          AS given,
       count(*) FILTER (WHERE a.status = 'APPROVED' AND s.recommendation IS NOT NULL) AS given_visited,
       count(*) FILTER (WHERE a.status = 'APPROVED' AND s.recommendation = 'NOT_ELIGIBLE') AS given_wrongly,
       count(*) FILTER (WHERE s.selected_by = 'RANDOM_CHECK' AND s.recommendation IS NOT NULL) AS random_visited,
       count(*) FILTER (WHERE s.selected_by = 'RANDOM_CHECK' AND s.recommendation = 'ELIGIBLE'
                          AND a.status = 'REJECTED')                          AS missed
FROM application a
LEFT JOIN survey s ON s.application_id = a.id AND s.round = a.round
WHERE a.school_id = current_school()
GROUP BY a.school_id, a.period_id;

-- Person and machine answers side by side, to judge whether a step may be automated
CREATE VIEW analytics.check_agreement AS
SELECT m.school_id, m.check_code, m.checker_version, count(*) AS compared,
       round(avg((m.result = p.result)::int), 3)                        AS agreement,
       count(*) FILTER (WHERE m.result = 'PASS' AND p.result <> 'PASS') AS wrongly_passed
FROM check_result m
JOIN LATERAL (
  SELECT x.result FROM check_result x
  WHERE x.application_id = m.application_id AND x.check_code = m.check_code
    AND x.document_id IS NOT DISTINCT FROM m.document_id AND x.checker = 'PERSON'
  ORDER BY x.created_at DESC LIMIT 1) p ON true
WHERE m.checker <> 'PERSON' AND m.school_id = current_school()
GROUP BY m.school_id, m.check_code, m.checker_version;

-- Links between applications in one period: an edge list any graph tool can load
CREATE VIEW analytics.application_link AS
SELECT a.school_id, a.period_id, a.id AS from_id, b.id AS to_id, 'SAME_FAMILY_CARD' AS kind
FROM application a
JOIN application b ON b.school_id = a.school_id AND b.period_id = a.period_id
                  AND b.family_card_hmac = a.family_card_hmac AND b.id > a.id
WHERE a.school_id = current_school()
UNION ALL
SELECT a.school_id, a.period_id, a.id, b.id, 'SAME_HOME'
FROM application a
JOIN home_location ha ON ha.application_id = a.id AND ha.source = 'FAMILY'
JOIN home_location hb ON hb.source = 'FAMILY' AND ST_DWithin(ha.point, hb.point, 30) -- metres
JOIN application b ON b.id = hb.application_id AND b.school_id = a.school_id
                  AND b.period_id = a.period_id AND b.id > a.id
WHERE a.school_id = current_school();

-- The Python service signs in with a login that has only this role
CREATE ROLE analytics_reader NOLOGIN;
GRANT USAGE  ON SCHEMA analytics TO analytics_reader;
GRANT SELECT ON ALL TABLES IN SCHEMA analytics TO analytics_reader;
```

## 9. Gaps found in the review, and the read-only views

Added on 19 December 2026 while building. It follows [Development plan](development-plan.md), "Gaps closed before the first migration". Four tables are new, so the schema now has 46 tables; [ERD](erd.md) still draws the first 42.

```sql
-- Run after script 8

-- 1. What screens need to know about the school
ALTER TABLE school ADD COLUMN time_zone text NOT NULL DEFAULT 'Asia/Jakarta'
  CHECK (time_zone IN ('Asia/Jakarta','Asia/Makassar','Asia/Jayapura'));
ALTER TABLE school ADD COLUMN phone text CHECK (phone ~ '^\+?[0-9 ]{6,20}$');
GRANT UPDATE (time_zone, phone) ON school TO aid_app;

-- 2. Consent wording is a setting with versions; a family keeps the version it saw
CREATE TABLE consent_text (
  school_id     uuid NOT NULL REFERENCES school,
  version       text NOT NULL CHECK (version ~ '^[0-9A-Za-z.-]{1,40}$'),
  summary       text NOT NULL CHECK (btrim(summary) <> ''),
  body          text NOT NULL CHECK (btrim(body) <> ''),
  published_by  uuid,
  published_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (school_id, version),
  FOREIGN KEY (school_id, published_by) REFERENCES user_account (school_id, id)
);
ALTER TABLE consent ADD FOREIGN KEY (school_id, text_version) REFERENCES consent_text (school_id, version);
CREATE TRIGGER keep_consent_text BEFORE UPDATE OR DELETE ON consent_text
  FOR EACH ROW EXECUTE FUNCTION forbid_rewrite();

-- 3. Accounts: first sign-in code, second factor, sessions, limits on tries
ALTER TABLE user_account ALTER COLUMN password_hash DROP NOT NULL;   -- a student before first sign-in
ALTER TABLE user_account
  ADD COLUMN first_code_hash       text,
  ADD COLUMN first_code_expires_at timestamptz,
  ADD COLUMN totp_secret_enc       bytea,
  ADD COLUMN totp_key_id           uuid,
  ADD COLUMN totp_enabled_at       timestamptz,
  ADD COLUMN totp_last_step        bigint,
  ADD COLUMN recovery_hashes       text[] NOT NULL DEFAULT '{}',
  ADD CHECK (num_nonnulls(first_code_hash, first_code_expires_at) IN (0, 2)),
  ADD CHECK (num_nonnulls(totp_secret_enc, totp_key_id) IN (0, 2)),
  ADD CHECK (totp_enabled_at IS NULL OR totp_secret_enc IS NOT NULL),
  ADD FOREIGN KEY (school_id, totp_key_id) REFERENCES encryption_key (school_id, id);

CREATE TABLE user_session (
  school_id         uuid NOT NULL REFERENCES school,
  id                uuid NOT NULL DEFAULT gen_random_uuid(),
  user_id           uuid NOT NULL,
  family_id         uuid NOT NULL,            -- every renewal of one sign-in
  token_hash        bytea NOT NULL CHECK (octet_length(token_hash) = 32),
  second_factor_ok  boolean NOT NULL DEFAULT false,
  created_at        timestamptz NOT NULL DEFAULT now(),
  expires_at        timestamptz NOT NULL,
  used_at           timestamptz,              -- set when renewed; a second use is theft
  revoked_at        timestamptz,
  PRIMARY KEY (school_id, id),
  FOREIGN KEY (school_id, user_id) REFERENCES user_account (school_id, id)
);
CREATE INDEX user_session_family_idx ON user_session (school_id, family_id);

CREATE TABLE attempt (
  school_id     uuid NOT NULL REFERENCES school,
  action        text NOT NULL CHECK (action IN ('SIGN_IN','FIRST_CODE','SECOND_FACTOR','NIK_CHECK')),
  subject_hmac  bytea NOT NULL,
  window_start  timestamptz NOT NULL,
  count         int NOT NULL DEFAULT 1,
  PRIMARY KEY (school_id, action, subject_hmac, window_start)
);

-- 4. History of what is not about one application: downloads, roles, settings
CREATE TABLE school_event (
  school_id    uuid NOT NULL REFERENCES school,
  id           uuid NOT NULL DEFAULT gen_random_uuid(),
  action       text NOT NULL CHECK (action IN ('EXPORT','UPLOAD','ROLE','USER','SETTING','KEY')),
  subject      text NOT NULL,
  actor_id     uuid,
  detail       jsonb NOT NULL DEFAULT '{}',
  occurred_at  timestamptz NOT NULL DEFAULT clock_timestamp(),
  PRIMARY KEY (school_id, id),
  FOREIGN KEY (school_id, actor_id) REFERENCES user_account (school_id, id)
);
CREATE TRIGGER school_event_append_only BEFORE UPDATE OR DELETE ON school_event
  FOR EACH ROW EXECUTE FUNCTION forbid_rewrite();

-- 5. Small previews are separate copies beside the original
ALTER TABLE document ADD COLUMN preview_key text
  CHECK (preview_key IS NULL OR starts_with(preview_key, school_id::text || '/'));

-- 6. The same policy and grants as script 7 for the new tables
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['consent_text','user_session','attempt','school_event'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY one_school ON %I USING (school_id = current_school())
                    WITH CHECK (school_id = current_school())', t);
  END LOOP;
END $$;
GRANT SELECT, INSERT ON consent_text, school_event TO aid_app;
GRANT SELECT, INSERT, UPDATE ON user_session TO aid_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON attempt TO aid_app;
GRANT SELECT, INSERT ON consent_text, school_event, user_session, attempt TO aid_import;

-- The server prints a one-time setup code on first start and stores only its hash
GRANT SELECT, UPDATE (setup_code_hash, setup_expires_at) ON installation TO aid_app;

-- 7. The numbers of a period, for the period page
GRANT USAGE ON SCHEMA analytics TO aid_app;
GRANT SELECT ON analytics.targeting, analytics.application_link TO aid_app;

-- 8. The assessors' queue: one row per application, from several modules, read only
CREATE VIEW case_queue WITH (security_invoker = true) AS
SELECT a.school_id, a.id AS application_id, a.period_id, a.status, a.round, a.submitted_at,
       a.lock_version, t.student_no, t.full_name, t.class_name,
       e.system_score, e.final_score, e.is_overridden, e.final_recommendation,
       s.id AS survey_id, s.surveyor_id, s.scheduled_for, s.visited_at, s.selected_by,
       (SELECT max(ev.occurred_at) FROM application_event ev
         WHERE ev.application_id = a.id AND ev.action = 'STATUS') AS status_since
FROM application a
JOIN student t ON t.school_id = a.school_id AND t.id = a.student_id
LEFT JOIN effective_score e ON e.application_id = a.id
LEFT JOIN survey s ON s.school_id = a.school_id AND s.application_id = a.id AND s.round = a.round
WHERE a.status <> 'DRAFT';
GRANT SELECT ON case_queue TO aid_app;

-- 9. Who may reach an application: building blocks check reach here instead of reading step tables
CREATE VIEW application_access WITH (security_invoker = true) AS
SELECT a.school_id, a.id AS application_id, a.period_id, a.status, a.round, t.user_id AS student_user_id,
       p.survey_rule, p.quota, a.submitted_at,
       (SELECT s.id FROM survey s WHERE s.school_id = a.school_id AND s.application_id = a.id AND s.round = a.round) AS survey_id,
       coalesce((SELECT array_agg(s.surveyor_id) FROM survey s
                 WHERE s.school_id = a.school_id AND s.application_id = a.id AND s.round = a.round), '{}') AS surveyor_ids
FROM application a
JOIN student t ON t.school_id = a.school_id AND t.id = a.student_id
JOIN aid_period p ON p.school_id = a.school_id AND p.id = a.period_id;

-- 10. What the family declared, for the visit form and the Excel preview to show beside what was found
CREATE VIEW declared_facts WITH (security_invoker = true) AS
SELECT a.school_id, a.id AS application_id, a.period_id, a.round, t.student_no, t.full_name, t.class_name,
       a.housing, a.parent_status, a.has_social_aid,
       (SELECT count(*) FROM household_member h WHERE h.application_id = a.id) AS people,
       (SELECT coalesce(sum(h.monthly_income), 0) FROM household_member h
         WHERE h.application_id = a.id AND h.relation IN ('FATHER','MOTHER','GUARDIAN')) AS parents_income
FROM application a
JOIN student t ON t.school_id = a.school_id AND t.id = a.student_id;

-- 11. Proposals waiting for agreement, with what an approver needs to judge them
CREATE VIEW approval_inbox WITH (security_invoker = true) AS
SELECT q.school_id, q.id AS request_id, q.action, q.proposal, q.reason, q.status, q.current_step, q.created_at,
       q.closed_at, q.requested_by, u.full_name AS requested_by_name, q.application_id, q.round, q.override_id,
       q.rubric_id, t.full_name AS student_name, t.student_no, t.class_name, a.period_id,
       e.final_score, e.system_score, s.recommendation AS visit_result, s.visited_at,
       coalesce((SELECT array_agg(su.user_id) FROM approval_step st
                 JOIN approval_step_user su ON su.school_id = st.school_id AND su.step_id = st.id
                 WHERE st.school_id = q.school_id AND st.workflow_id = q.workflow_id AND st.step_no = q.current_step), '{}') AS approver_ids,
       coalesce((SELECT st.allow_own FROM approval_step st WHERE st.school_id = q.school_id
                 AND st.workflow_id = q.workflow_id AND st.step_no = q.current_step), false) AS allow_own
FROM approval_request q
JOIN user_account u ON u.school_id = q.school_id AND u.id = q.requested_by
LEFT JOIN application a ON a.school_id = q.school_id AND a.id = q.application_id
LEFT JOIN student t ON t.school_id = a.school_id AND t.id = a.student_id
LEFT JOIN effective_score e ON e.application_id = q.application_id
LEFT JOIN survey s ON s.school_id = q.school_id AND s.application_id = q.application_id AND s.round = q.round;
GRANT SELECT ON application_access, declared_facts, approval_inbox TO aid_app;
```

## 10. Background jobs (River)

River keeps its job queue in its own PostgreSQL schema, iver, so its tables have no school_id and no row-level security. A job therefore carries its school in its arguments, and its worker opens its own transaction with SET LOCAL ROLE aid_app and that school before touching any application table.

The script is produced, not written by hand:

```sh
river migrate-get --all --exclude-version 1 --up --schema river
```

It is split into one goose block per River version and marked `NO TRANSACTION`, because River's version 4 adds the enum value `pending` and version 4's later statements use it. PostgreSQL refuses to use a new enum value in the transaction that added it. The file ends by granting the role `aid_jobs` the tables of the `river` schema and giving `aid_jobs` to `aid_app`. server migrate then creates the login `aid_server` (no inheritance), which may only `SET ROLE aid_app` and work River's tables through `aid_jobs`. Regenerate the file only for a River upgrade, as a new file.