-- Script 3 of docs/database-schema.md: History and suggestions. Copied as written; never edited once applied.
-- +goose Up
-- +goose StatementBegin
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

-- +goose StatementEnd
