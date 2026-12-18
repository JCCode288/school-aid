-- Script 1 of docs/database-schema.md: Core. Copied as written; never edited once applied.
-- +goose Up
-- +goose StatementBegin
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

-- +goose StatementEnd
