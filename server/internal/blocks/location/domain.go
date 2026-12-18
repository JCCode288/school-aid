// Package location owns where the home is, the phone's readings, the regions and the distance to school.
package location

import (
	"regexp"
	"strings"

	"schoolaid/internal/contract"
)

type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// CheckPoint refuses a position outside Indonesia, which also catches swapped coordinates.
func CheckPoint(p Point) error {
	if p.Lon < 95 || p.Lon > 141.1 || p.Lat < -11.1 || p.Lat > 6.1 {
		return contract.Invalid("position_outside_indonesia", "point")
	}
	return nil
}

var villageCode = regexp.MustCompile(`^\d{2}\.\d{2}\.\d{2}\.\d{4}$`)

type HomeInput struct {
	VillageCode string   `json:"village_code"`
	Address     string   `json:"address"`
	Point       *Point   `json:"point"`
	AccuracyM   *float64 `json:"accuracy_m"`
	Method      string   `json:"method"`
}

func CheckHome(h HomeInput, requirePoint bool) error {
	switch {
	case !villageCode.MatchString(h.VillageCode):
		return contract.Invalid("village_required", "village_code")
	case strings.TrimSpace(h.Address) == "":
		return contract.Invalid("required", "address")
	case h.Point == nil && requirePoint:
		return contract.Invalid("home_position_missing", "point")
	case h.Point != nil && h.Method != "PHONE_GPS" && h.Method != "MAP_PIN":
		return contract.Invalid("value_not_allowed", "method")
	}
	if h.Point != nil {
		return CheckPoint(*h.Point)
	}
	return nil
}

type ReadingInput struct {
	ID         *contract.ID   `json:"id"`
	Purpose    string         `json:"purpose"`
	Permission string         `json:"permission"`
	Point      *Point         `json:"point"`
	AccuracyM  *float64       `json:"accuracy_m"`
	DeviceTime *string        `json:"device_time"`
	Raw        map[string]any `json:"raw"`
}

// CheckReading keeps a refused position too, with its reason; only a granted one has a point.
func CheckReading(r ReadingInput) error {
	switch r.Purpose {
	case "FORM_OPENED", "PHOTO", "HOME_PIN", "SURVEY":
	default:
		return contract.Invalid("value_not_allowed", "purpose")
	}
	switch r.Permission {
	case "GRANTED":
		if r.Point == nil {
			return contract.Invalid("position_missing", "point")
		}
		return CheckPoint(*r.Point)
	case "DENIED", "UNAVAILABLE":
		if r.Point != nil {
			return contract.Invalid("value_not_allowed", "point")
		}
		return nil
	}
	return contract.Invalid("value_not_allowed", "permission")
}
