-- Script 8 of docs/database-schema.md: Analytics views. Copied as written; never edited once applied.
-- +goose Up
-- +goose StatementBegin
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

-- +goose StatementEnd
