-- Script 6 of docs/database-schema.md: Approval workflow. Copied as written; never edited once applied.
-- +goose Up
-- +goose StatementBegin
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

-- +goose StatementEnd
