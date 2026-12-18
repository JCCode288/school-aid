-- Script 4 of docs/database-schema.md: Formula changes and score overrides. Copied as written; never edited once applied.
-- +goose Up
-- +goose StatementBegin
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

-- +goose StatementEnd
