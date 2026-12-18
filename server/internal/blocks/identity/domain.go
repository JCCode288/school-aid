// Package identity owns the school, its people, their rights, its students and its encryption keys.
package identity

import (
	"regexp"
	"strings"
	"time"

	"schoolaid/internal/contract"
)

const (
	KindApplicant = "APPLICANT"
	KindStaff     = "STAFF"

	PurposeNIK       = "NIK_ENCRYPT"
	PurposeNIKHash   = "NIK_HASH"
	PurposeKKHash    = "KK_HASH"
	PurposeSecondKey = "SECOND_FACTOR"

	SecondFactorNone     = "NONE"
	SecondFactorRequired = "REQUIRED"
	SecondFactorSetup    = "SETUP"
	SecondFactorOK       = "OK"
)

var KeyPurposes = []string{PurposeNIK, PurposeNIKHash, PurposeKKHash, PurposeSecondKey}

func SessionLength(staff bool) time.Duration {
	if staff {
		return 12 * time.Hour
	}
	return 30 * 24 * time.Hour
}

func NormalizeLogin(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func CheckPassword(p string) error {
	if len([]rune(p)) < 8 {
		return contract.Invalid("password_too_short", "password")
	}
	if common[strings.ToLower(p)] {
		return contract.Invalid("password_too_common", "password")
	}
	return nil
}

var common = map[string]bool{"12345678": true, "password": true, "123456789": true, "qwertyui": true,
	"11111111": true, "sandi123": true, "rahasia1": true, "bismillah": true, "indonesia": true}

// First sign-in codes avoid letters that look alike on paper or a screen.
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func FirstCode(random []byte) string {
	b := make([]byte, 8)
	for i := range b {
		b[i] = codeAlphabet[int(random[i])%len(codeAlphabet)]
	}
	return string(b)
}

func FirstCodeLength() time.Duration { return 7 * 24 * time.Hour }

func NormalizeCode(s string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
}

var nikPattern = regexp.MustCompile(`^\d{16}$`)

// CleanNIK removes spaces and dots; a NIK is 16 digits.
func CleanNIK(s string) (string, error) {
	n := strings.NewReplacer(" ", "", ".", "", "-", "").Replace(strings.TrimSpace(s))
	if !nikPattern.MatchString(n) {
		return "", contract.Invalid("nik_format", "nik")
	}
	return n, nil
}

// CleanKK applies the same rule to the family card number.
func CleanKK(s string) (string, error) {
	n := strings.NewReplacer(" ", "", ".", "", "-", "").Replace(strings.TrimSpace(s))
	if !nikPattern.MatchString(n) {
		return "", contract.Invalid("family_card_format", "family_card")
	}
	return n, nil
}

type StudentRow struct {
	StudentNo string  `json:"student_no"`
	FullName  string  `json:"full_name"`
	BirthDate string  `json:"birth_date"`
	ClassName string  `json:"class_name"`
	NIK       *string `json:"nik"`
}

// CheckStudents names every bad row; the list is loaded only when there are none.
func CheckStudents(rows []StudentRow, today time.Time) []contract.RowProblem {
	var problems []contract.RowProblem
	seenNo := map[string]int{}
	seenNIK := map[string]int{}
	add := func(i int, field, code string) {
		problems = append(problems, contract.RowProblem{Row: i + 1, Field: field, Code: code})
	}
	for i, r := range rows {
		no := strings.TrimSpace(r.StudentNo)
		if no == "" {
			add(i, "student_no", "required")
		} else if _, dup := seenNo[no]; dup {
			add(i, "student_no", "duplicate_in_file")
		} else {
			seenNo[no] = i
		}
		if strings.TrimSpace(r.FullName) == "" {
			add(i, "full_name", "required")
		}
		if strings.TrimSpace(r.ClassName) == "" {
			add(i, "class_name", "required")
		}
		born, err := time.Parse("2006-01-02", r.BirthDate)
		switch {
		case err != nil:
			add(i, "birth_date", "date_format")
		case born.After(today):
			add(i, "birth_date", "date_in_future")
		}
		if r.NIK != nil && strings.TrimSpace(*r.NIK) != "" {
			n, err := CleanNIK(*r.NIK)
			if err != nil {
				add(i, "nik", "nik_format")
			} else if _, dup := seenNIK[n]; dup {
				add(i, "nik", "duplicate_in_file")
			} else {
				seenNIK[n] = i
			}
		}
	}
	return problems
}

func Last4(nik string) string { return nik[len(nik)-4:] }
