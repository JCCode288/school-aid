// Package evidence owns the kinds of files, the albums, their captions and their limits.
package evidence

import (
	"bytes"
	"net/http"
	"strings"

	"schoolaid/internal/contract"
)

const MaxFileBytes = 25 << 20

type Kind struct {
	Code           string   `db:"code" json:"code"`
	Label          string   `db:"label" json:"label"`
	Instructions   string   `db:"instructions" json:"instructions"`
	Accepts        string   `db:"accepts" json:"accepts"`
	MinFiles       int      `db:"min_files" json:"min_files"`
	MaxFiles       int      `db:"max_files" json:"max_files"`
	CountsToward   *string  `db:"counts_toward" json:"counts_toward"`
	CaptionRule    string   `db:"caption_rule" json:"caption_rule"`
	QuickCaptions  []string `db:"-" json:"quick_captions"`
	RecordPosition bool     `db:"record_position" json:"record_position"`
	SortNo         int      `db:"sort_no" json:"sort_no"`
	IsActive       bool     `db:"is_active" json:"is_active"`
	Required       bool     `db:"-" json:"required"`
}

// Sniff reads the type from the bytes, never from the name the phone gave.
func Sniff(head []byte) (string, error) {
	if len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")) {
		brand := string(head[8:12])
		if strings.HasPrefix(brand, "hei") || strings.HasPrefix(brand, "hev") || brand == "mif1" || brand == "msf1" {
			return "", contract.Invalid("heic_not_supported", "file")
		}
	}
	mime := http.DetectContentType(head)
	switch mime {
	case "image/jpeg", "image/png", "image/webp", "application/pdf":
		return mime, nil
	}
	return "", contract.Invalid("file_type_not_allowed", "file")
}

func Accepts(k Kind, mime string) bool {
	isPDF := mime == "application/pdf"
	switch k.Accepts {
	case "PHOTO":
		return !isPDF
	case "FILE":
		return isPDF
	}
	return true
}

// Group is the kind whose limit this kind shares, for example inside and outside house photos.
func Group(k Kind) string {
	if k.CountsToward != nil {
		return *k.CountsToward
	}
	return k.Code
}

// CheckLimit refuses a new file over the limit of its kind or its group. A retake is not counted.
func CheckLimit(kind Kind, kinds map[string]Kind, live map[string]int, retake bool) error {
	if retake {
		return nil
	}
	if live[kind.Code]+1 > kind.MaxFiles {
		return contract.Conflict("evidence_limit_reached")
	}
	root := Group(kind)
	rootKind, ok := kinds[root]
	if !ok {
		return nil
	}
	total := 0
	for code, n := range live {
		if k, ok := kinds[code]; ok && Group(k) == root {
			total += n
		}
	}
	if total+1 > rootKind.MaxFiles {
		return contract.Conflict("evidence_limit_reached")
	}
	return nil
}

func CheckCaption(k Kind, caption *string) error {
	if caption == nil || strings.TrimSpace(*caption) == "" {
		if k.CaptionRule == "REQUIRED" {
			return contract.Invalid("caption_required", "caption")
		}
		return nil
	}
	if k.CaptionRule == "OFF" {
		return contract.Invalid("caption_not_used", "caption")
	}
	if len([]rune(*caption)) > 300 {
		return contract.Invalid("caption_too_long", "caption")
	}
	return nil
}

func CheckKind(k Kind) error {
	switch {
	case strings.TrimSpace(k.Label) == "":
		return contract.Invalid("required", "label")
	case k.MinFiles < 1 || k.MaxFiles < k.MinFiles || k.MaxFiles > 50:
		return contract.Invalid("limits_invalid", "max_files")
	case k.Accepts != "PHOTO" && k.Accepts != "FILE" && k.Accepts != "BOTH":
		return contract.Invalid("value_not_allowed", "accepts")
	case k.CaptionRule != "OFF" && k.CaptionRule != "OPTIONAL" && k.CaptionRule != "REQUIRED":
		return contract.Invalid("value_not_allowed", "caption_rule")
	}
	return nil
}
