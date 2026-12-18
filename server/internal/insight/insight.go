// Package insight keeps one row per case without names, and shows whether aid reached the right students.
// It reads prepared views and listens to events; it never changes another module.
package insight

import (
	"context"
	"database/sql"
	"errors"
	"math"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
	"schoolaid/internal/platform/web"
)

// ---------- domain ----------

// IncomePerPerson is the parents' income divided over the household, the figure charts compare over years.
func IncomePerPerson(f contract.Facts) *int64 {
	if f.HouseholdSize == 0 {
		return nil
	}
	v := int64(math.Round(float64(f.ParentsIncome) / float64(f.HouseholdSize)))
	return &v
}

// ---------- store ----------

type Store struct{}

func (Store) SaveCase(ctx context.Context, e contract.Scored) error {
	t := db.Tx(ctx)
	if _, err := t.ExecContext(ctx, `DELETE FROM case_feature WHERE application_id = $1`, e.ApplicationID); err != nil {
		return err
	}
	var district *string
	if e.DistrictCode != "" {
		var ok bool
		if err := t.GetContext(ctx, &ok, `SELECT EXISTS (SELECT 1 FROM region WHERE code = $1)`, e.DistrictCode); err != nil {
			return err
		}
		if ok {
			district = &e.DistrictCode
		}
	}
	f := e.Facts
	_, err := t.ExecContext(ctx, `INSERT INTO case_feature (school_id, application_id, period_start, poverty_line, income_per_person,
		area_need, distance_km, dependents, employment, housing, has_social_aid, parent_status, district_code)
		VALUES (current_school(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		e.ApplicationID, e.PeriodStart, e.PovertyLine, IncomePerPerson(f), f.AreaNeed, f.DistanceKm, f.InEducation,
		nonEmpty(f.Employment), nonEmpty(f.Housing), f.HasSocialAid, nonEmpty(f.ParentStatus), district)
	return err
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (Store) caseID(ctx context.Context, app uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.Tx(ctx).GetContext(ctx, &id, `SELECT id FROM case_feature WHERE application_id = $1`, app)
	return id, err
}

func (s Store) SaveVisit(ctx context.Context, e contract.VisitRecorded) error {
	id, err := s.caseID(ctx, e.ApplicationID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = db.Tx(ctx).ExecContext(ctx, `INSERT INTO case_outcome (school_id, case_id, survey_result, selected_by)
		VALUES (current_school(), $1, $2, $3) ON CONFLICT (school_id, case_id) DO UPDATE
		SET survey_result = EXCLUDED.survey_result, selected_by = EXCLUDED.selected_by, recorded_at = now()`,
		id, e.Recommendation, e.SelectedBy)
	return err
}

func (s Store) SaveResult(ctx context.Context, e contract.Decided) error {
	id, err := s.caseID(ctx, e.ApplicationID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = db.Tx(ctx).ExecContext(ctx, `INSERT INTO case_outcome (school_id, case_id, final_result)
		VALUES (current_school(), $1, $2) ON CONFLICT (school_id, case_id) DO UPDATE
		SET final_result = EXCLUDED.final_result, recorded_at = now()`, id, e.Result)
	return err
}

type Numbers struct {
	Given         int `db:"given" json:"given"`
	GivenVisited  int `db:"given_visited" json:"given_visited"`
	GivenWrongly  int `db:"given_wrongly" json:"given_wrongly"`
	RandomVisited int `db:"random_visited" json:"random_visited"`
	Missed        int `db:"missed" json:"missed"`
	Quota         int `db:"quota" json:"quota"`
	Applications  int `db:"applications" json:"applications"`
	Overridden    int `db:"overridden" json:"overridden"`
	Rejected      int `db:"rejected" json:"rejected"`
	Waiting       int `db:"waiting" json:"waiting"`
}

func (Store) Numbers(ctx context.Context, period uuid.UUID) (Numbers, error) {
	var n Numbers
	err := db.Tx(ctx).GetContext(ctx, &n, `SELECT
		coalesce(t.given, 0) AS given, coalesce(t.given_visited, 0) AS given_visited, coalesce(t.given_wrongly, 0) AS given_wrongly,
		coalesce(t.random_visited, 0) AS random_visited, coalesce(t.missed, 0) AS missed,
		coalesce((SELECT max(quota) FROM application_access WHERE period_id = $1), 0) AS quota,
		(SELECT count(*) FROM case_queue WHERE period_id = $1 AND status <> 'WITHDRAWN') AS applications,
		(SELECT count(*) FROM case_queue WHERE period_id = $1 AND is_overridden) AS overridden,
		(SELECT count(*) FROM case_queue WHERE period_id = $1 AND status = 'REJECTED') AS rejected,
		(SELECT count(*) FROM case_queue WHERE period_id = $1 AND status NOT IN ('APPROVED','REJECTED','WITHDRAWN')) AS waiting
		FROM (SELECT 1) one LEFT JOIN analytics.targeting t ON t.period_id = $1`, period)
	return n, err
}

// ---------- service and routes ----------

type Service struct{ store Store }

func NewService(bus contract.Bus) *Service {
	s := &Service{}
	bus.Subscribe("Scored", func(ctx context.Context, e contract.Event) error { return s.store.SaveCase(ctx, e.(contract.Scored)) })
	bus.Subscribe("VisitRecorded", func(ctx context.Context, e contract.Event) error {
		return s.store.SaveVisit(ctx, e.(contract.VisitRecorded))
	})
	bus.Subscribe("Decided", func(ctx context.Context, e contract.Event) error {
		return s.store.SaveResult(ctx, e.(contract.Decided))
	})
	return s
}

func (s *Service) Routes() []web.Route {
	return []web.Route{{Method: "GET", Path: "/periods/{id}/numbers", Right: "REPORT_READ", Handle: s.numbers}}
}

func (s *Service) numbers(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	n, err := s.store.Numbers(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return web.OK(c, n)
}
