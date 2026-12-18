package location

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
)

type Store struct{}

type Region struct {
	Code       string  `db:"code" json:"code"`
	Name       string  `db:"name" json:"name"`
	Level      string  `db:"level" json:"level"`
	ParentCode *string `db:"parent_code" json:"parent_code"`
}

func (Store) Regions(ctx context.Context, parent string) ([]Region, error) {
	rs := []Region{}
	err := db.Tx(ctx).SelectContext(ctx, &rs, `SELECT code, name, level, parent_code FROM region
		WHERE ($1 = '' AND parent_code IS NULL) OR parent_code = $1 ORDER BY name`, parent)
	return rs, err
}

// Villages lists every loaded village with its district; only the districts the school serves are loaded.
func (Store) Villages(ctx context.Context) ([]Region, error) {
	rs := []Region{}
	err := db.Tx(ctx).SelectContext(ctx, &rs, `SELECT v.code, v.name || ', ' || coalesce(d.name, '') AS name, v.level, v.parent_code
		FROM region v LEFT JOIN region d ON d.code = v.parent_code WHERE v.level = 'VILLAGE' ORDER BY v.name`)
	return rs, err
}

type Access struct {
	Status        string         `db:"status"`
	StudentUserID *uuid.UUID     `db:"student_user_id"`
	SurveyorIDs   pq.StringArray `db:"surveyor_ids"`
}

func (Store) Access(ctx context.Context, app uuid.UUID) (Access, error) {
	var a Access
	err := db.Tx(ctx).GetContext(ctx, &a, `SELECT status, student_user_id, surveyor_ids::text[] FROM application_access
		WHERE application_id = $1`, app)
	if errors.Is(err, sql.ErrNoRows) {
		return a, contract.NotFound()
	}
	return a, err
}

func (Store) AddReading(ctx context.Context, id, app uuid.UUID, r ReadingInput) error {
	raw, err := json.Marshal(r.Raw)
	if err != nil || r.Raw == nil {
		raw = []byte("{}")
	}
	var lon, lat *float64
	if r.Point != nil {
		lon, lat = &r.Point.Lon, &r.Point.Lat
	}
	var device *time.Time
	if r.DeviceTime != nil {
		if t, err := time.Parse(time.RFC3339, *r.DeviceTime); err == nil {
			device = &t
		}
	}
	_, err = db.Tx(ctx).ExecContext(ctx, `INSERT INTO location_reading (id, school_id, application_id, purpose, permission,
		point, accuracy_m, device_time, raw)
		VALUES ($1, current_school(), $2, $3, $4,
		CASE WHEN $5::float8 IS NULL THEN NULL ELSE ST_SetSRID(ST_MakePoint($5, $6), 4326)::geography END, $7, $8, $9)
		ON CONFLICT (school_id, id) DO NOTHING`,
		id, app, r.Purpose, r.Permission, lon, lat, r.AccuracyM, device, raw)
	return err
}

func (Store) SetHome(ctx context.Context, app uuid.UUID, source string, h HomeInput, by uuid.UUID) error {
	var lon, lat *float64
	var method *string
	if h.Point != nil {
		lon, lat, method = &h.Point.Lon, &h.Point.Lat, &h.Method
	}
	_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO home_location (school_id, application_id, source, village_code,
		address, point, accuracy_m, method, recorded_by)
		VALUES (current_school(), $1, $2, $3, $4,
		CASE WHEN $5::float8 IS NULL THEN NULL ELSE ST_SetSRID(ST_MakePoint($5, $6), 4326)::geography END, $7, $8, $9)
		ON CONFLICT (school_id, application_id, source) DO UPDATE SET village_code = EXCLUDED.village_code,
		address = EXCLUDED.address, point = EXCLUDED.point, accuracy_m = EXCLUDED.accuracy_m, method = EXCLUDED.method,
		recorded_by = EXCLUDED.recorded_by, recorded_at = now()`,
		app, source, h.VillageCode, h.Address, lon, lat, h.AccuracyM, method, by)
	return err
}

type Home struct {
	Source      string   `db:"source" json:"source"`
	VillageCode string   `db:"village_code" json:"village_code"`
	VillageName *string  `db:"village_name" json:"village_name"`
	Address     *string  `db:"address" json:"address"`
	Lat         *float64 `db:"lat" json:"lat"`
	Lon         *float64 `db:"lon" json:"lon"`
	AccuracyM   *float64 `db:"accuracy_m" json:"accuracy_m"`
	Method      *string  `db:"method" json:"method"`
	RouteKm     *float64 `db:"route_km" json:"route_km"`
}

func (Store) Homes(ctx context.Context, app uuid.UUID) ([]Home, error) {
	hs := []Home{}
	err := db.Tx(ctx).SelectContext(ctx, &hs, `SELECT h.source, h.village_code, r.name AS village_name, h.address,
		ST_Y(h.point::geometry) AS lat, ST_X(h.point::geometry) AS lon, h.accuracy_m, h.method, h.route_km
		FROM home_location h LEFT JOIN region r ON r.code = h.village_code
		WHERE h.application_id = $1 ORDER BY h.source`, app)
	return hs, err
}

type Check struct {
	KmToSchool     *float64 `db:"km_to_school" json:"km_to_school"`
	AreaNeed       *float64 `db:"area_need" json:"area_need"`
	PinGapM        *float64 `db:"pin_gap_m" json:"pin_gap_m"`
	WeakGPS        *bool    `db:"weak_gps" json:"weak_gps"`
	OutsideVillage *bool    `db:"outside_village" json:"outside_village"`
}

func (Store) Check(ctx context.Context, app uuid.UUID) (*Check, error) {
	var c Check
	err := db.Tx(ctx).GetContext(ctx, &c, `SELECT km_to_school::float8, area_need::float8, pin_gap_m::float8, weak_gps,
		outside_village FROM location_check WHERE application_id = $1`, app)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &c, err
}

type Reading struct {
	Purpose    string    `db:"purpose" json:"purpose"`
	Permission string    `db:"permission" json:"permission"`
	Lat        *float64  `db:"lat" json:"lat"`
	Lon        *float64  `db:"lon" json:"lon"`
	AccuracyM  *float64  `db:"accuracy_m" json:"accuracy_m"`
	RecordedAt time.Time `db:"recorded_at" json:"recorded_at"`
}

func (Store) Readings(ctx context.Context, app uuid.UUID) ([]Reading, error) {
	rs := []Reading{}
	err := db.Tx(ctx).SelectContext(ctx, &rs, `SELECT purpose, permission, ST_Y(point::geometry) AS lat,
		ST_X(point::geometry) AS lon, accuracy_m, recorded_at FROM location_reading WHERE application_id = $1
		ORDER BY recorded_at`, app)
	return rs, err
}

func (Store) VillageOf(ctx context.Context, app uuid.UUID) (string, error) {
	var code string
	err := db.Tx(ctx).GetContext(ctx, &code, `SELECT village_code FROM home_location WHERE application_id = $1
		ORDER BY (source = 'SURVEYOR') DESC LIMIT 1`, app)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return code, err
}

func (Store) SetRouteKm(ctx context.Context, app uuid.UUID, km *float64) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `UPDATE home_location SET route_km = $2 WHERE application_id = $1 AND source = 'FAMILY'`, app, km)
	return err
}

type SchoolPoint struct {
	Lat *float64 `db:"lat" json:"lat"`
	Lon *float64 `db:"lon" json:"lon"`
}

func (Store) SchoolPoint(ctx context.Context) (SchoolPoint, error) {
	var p SchoolPoint
	err := db.Tx(ctx).GetContext(ctx, &p, `SELECT ST_Y(location::geometry) AS lat, ST_X(location::geometry) AS lon
		FROM school WHERE id = current_school()`)
	return p, err
}
