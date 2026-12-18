-- Script 9: gaps found in the review of 18 December 2026 (docs/development-plan.md).
-- +goose Up
-- +goose StatementBegin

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
-- +goose StatementEnd
