package location

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"schoolaid/internal/contract"
)

type Service struct{ store Store }

func NewService() *Service { return &Service{} }

func (s *Service) access(ctx context.Context, actor contract.Actor, right string, app uuid.UUID) (Access, error) {
	a, err := s.store.Access(ctx, app)
	if err != nil {
		return a, err
	}
	switch actor.Reach(right) {
	case contract.ReachSchool:
		return a, nil
	case contract.ReachOwn:
		if a.StudentUserID != nil && *a.StudentUserID == actor.UserID {
			return a, nil
		}
	case contract.ReachAssigned:
		if slices.Contains(a.SurveyorIDs, actor.UserID.String()) {
			return a, nil
		}
	}
	return a, contract.NotFound()
}

func (s *Service) Villages(ctx context.Context) ([]Region, error) { return s.store.Villages(ctx) }

func (s *Service) Regions(ctx context.Context, parent string) ([]Region, error) {
	return s.store.Regions(ctx, parent)
}

// AddReading keeps every position the phone reports, also a refusal with its reason.
func (s *Service) AddReading(ctx context.Context, actor contract.Actor, right string, app uuid.UUID, r ReadingInput) (uuid.UUID, error) {
	if _, err := s.access(ctx, actor, right, app); err != nil {
		return uuid.Nil, err
	}
	if err := CheckReading(r); err != nil {
		return uuid.Nil, err
	}
	id := uuid.New()
	if r.ID != nil {
		id = *r.ID
	}
	return id, s.store.AddReading(ctx, id, app, r)
}

func (s *Service) SetHomeByFamily(ctx context.Context, actor contract.Actor, app uuid.UUID, h HomeInput) error {
	a, err := s.access(ctx, actor, "APPLICATION_FILL", app)
	if err != nil {
		return err
	}
	if a.Status != "DRAFT" && a.Status != "REVISION" {
		return contract.Conflict("application_locked")
	}
	if err := CheckHome(h, true); err != nil {
		return err
	}
	return s.store.SetHome(ctx, app, "FAMILY", h, actor.UserID)
}

// SetHomeByVisitor records where the assessor found the home; the family's pin stays as it was.
func (s *Service) SetHomeByVisitor(ctx context.Context, actor contract.Actor, app uuid.UUID, h HomeInput) error {
	if _, err := s.access(ctx, actor, "VISIT_RECORD", app); err != nil {
		return err
	}
	if err := CheckHome(h, true); err != nil {
		return err
	}
	return s.store.SetHome(ctx, app, "SURVEYOR", h, actor.UserID)
}

func (s *Service) SetRouteKm(ctx context.Context, actor contract.Actor, app uuid.UUID, km *float64) error {
	if km != nil && (*km < 0 || *km > 9999) {
		return contract.Invalid("value_not_allowed", "route_km")
	}
	return s.store.SetRouteKm(ctx, app, km)
}

type View struct {
	Homes    []Home      `json:"homes"`
	Check    *Check      `json:"check"`
	Readings []Reading   `json:"readings"`
	School   SchoolPoint `json:"school"`
}

func (s *Service) View(ctx context.Context, actor contract.Actor, app uuid.UUID) (View, error) {
	if _, err := s.access(ctx, actor, "APPLICATION_READ", app); err != nil {
		if _, err2 := s.access(ctx, actor, "VISIT_RECORD", app); err2 != nil {
			return View{}, err
		}
	}
	var v View
	var err error
	if v.Homes, err = s.store.Homes(ctx, app); err != nil {
		return v, err
	}
	if !actor.IsStaff {
		return v, nil
	}
	if v.Check, err = s.store.Check(ctx, app); err != nil {
		return v, err
	}
	if v.Readings, err = s.store.Readings(ctx, app); err != nil {
		return v, err
	}
	v.School, err = s.store.SchoolPoint(ctx)
	return v, err
}

// Hints gives distance and area need for scoring and the case page; neither carries a weight yet.
func (s *Service) Hints(ctx context.Context, app uuid.UUID) (km, need *float64, village string, err error) {
	c, err := s.store.Check(ctx, app)
	if err != nil {
		return nil, nil, "", err
	}
	village, err = s.store.VillageOf(ctx, app)
	if c == nil {
		return nil, nil, village, err
	}
	return c.KmToSchool, c.AreaNeed, village, err
}

// Address gives where the family said it lives, for the visit list.
func (s *Service) Address(ctx context.Context, app uuid.UUID) (string, string, error) {
	hs, err := s.store.Homes(ctx, app)
	if err != nil {
		return "", "", err
	}
	for _, h := range hs {
		if h.Source == "FAMILY" {
			addr, village := "", ""
			if h.Address != nil {
				addr = *h.Address
			}
			if h.VillageName != nil {
				village = *h.VillageName
			}
			return addr, village, nil
		}
	}
	return "", "", nil
}
