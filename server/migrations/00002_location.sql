-- Script 2 of docs/database-schema.md: Location. Copied as written; never edited once applied.
-- +goose Up
-- +goose StatementBegin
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

-- +goose StatementEnd
