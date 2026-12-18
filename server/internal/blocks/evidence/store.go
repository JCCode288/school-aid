package evidence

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

type kindRow struct {
	Kind
	Quick pq.StringArray `db:"quick_captions"`
}

func (Store) Kinds(ctx context.Context, all bool) ([]Kind, error) {
	var rows []kindRow
	err := db.Tx(ctx).SelectContext(ctx, &rows, `SELECT code, label, instructions, accepts, min_files, max_files,
		counts_toward, caption_rule, quick_captions, record_position, sort_no, is_active
		FROM evidence_type WHERE $1 OR is_active ORDER BY sort_no, code`, all)
	ks := make([]Kind, 0, len(rows))
	for _, r := range rows {
		r.Kind.QuickCaptions = []string(r.Quick)
		if r.Kind.QuickCaptions == nil {
			r.Kind.QuickCaptions = []string{}
		}
		ks = append(ks, r.Kind)
	}
	return ks, err
}

func (Store) SaveKind(ctx context.Context, k Kind, create bool) error {
	q := `INSERT INTO evidence_type (school_id, code, label, instructions, accepts, min_files, max_files, counts_toward,
		caption_rule, quick_captions, record_position, sort_no, is_active)
		VALUES (current_school(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`
	if !create {
		q = `UPDATE evidence_type SET label = $2, instructions = $3, accepts = $4, min_files = $5, max_files = $6,
			counts_toward = $7, caption_rule = $8, quick_captions = $9, record_position = $10, sort_no = $11, is_active = $12
			WHERE code = $1`
	}
	res, err := db.Tx(ctx).ExecContext(ctx, q, k.Code, k.Label, k.Instructions, k.Accepts, k.MinFiles, k.MaxFiles,
		k.CountsToward, k.CaptionRule, pq.StringArray(k.QuickCaptions), k.RecordPosition, k.SortNo, k.IsActive)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return contract.NotFound()
	}
	return nil
}

type Access struct {
	ApplicationID uuid.UUID      `db:"application_id"`
	Status        string         `db:"status"`
	Round         int            `db:"round"`
	StudentUserID *uuid.UUID     `db:"student_user_id"`
	SurveyID      *uuid.UUID     `db:"survey_id"`
	SurveyorIDs   pq.StringArray `db:"surveyor_ids"`
}

func (Store) Access(ctx context.Context, app uuid.UUID) (Access, error) {
	var a Access
	err := db.Tx(ctx).GetContext(ctx, &a, `SELECT application_id, status, round, student_user_id, survey_id, surveyor_ids::text[]
		FROM application_access WHERE application_id = $1`, app)
	if errors.Is(err, sql.ErrNoRows) {
		return a, contract.NotFound()
	}
	return a, err
}

type Document struct {
	ID         uuid.UUID  `db:"id" json:"id"`
	AppID      uuid.UUID  `db:"application_id" json:"application_id"`
	SurveyID   *uuid.UUID `db:"survey_id" json:"survey_id"`
	Type       string     `db:"type" json:"type"`
	StorageKey string     `db:"storage_key" json:"-"`
	PreviewKey *string    `db:"preview_key" json:"-"`
	HasPreview bool       `db:"has_preview" json:"has_preview"`
	Mime       string     `db:"mime_type" json:"mime_type"`
	Size       int64      `db:"size_bytes" json:"size_bytes"`
	SHA256     []byte     `db:"sha256" json:"-"`
	Source     string     `db:"source" json:"source"`
	TakenAt    *time.Time `db:"taken_at" json:"taken_at"`
	ReadingID  *uuid.UUID `db:"reading_id" json:"reading_id"`
	ReplacesID *uuid.UUID `db:"replaces_id" json:"replaces_id"`
	Caption    *string    `db:"caption" json:"caption"`
	SortNo     int        `db:"sort_no" json:"sort_no"`
	RemovedAt  *time.Time `db:"removed_at" json:"removed_at"`
	ReplacedBy *uuid.UUID `db:"replaced_by" json:"replaced_by"`
	Review     string     `db:"review_status" json:"review_status"`
	UploadedAt time.Time  `db:"uploaded_at" json:"uploaded_at"`
}

const docColumns = `d.id, d.application_id, d.survey_id, d.type, d.storage_key, d.preview_key, d.preview_key IS NOT NULL AS has_preview,
	d.mime_type, d.size_bytes, d.sha256, d.source, d.taken_at, d.reading_id, d.replaces_id, d.caption, d.sort_no,
	d.removed_at, (SELECT n.id FROM document n WHERE n.replaces_id = d.id LIMIT 1) AS replaced_by, d.review_status, d.uploaded_at`

func (Store) Documents(ctx context.Context, app uuid.UUID) ([]Document, error) {
	ds := []Document{}
	err := db.Tx(ctx).SelectContext(ctx, &ds, `SELECT `+docColumns+` FROM document d WHERE d.application_id = $1
		ORDER BY d.type, d.sort_no, d.uploaded_at`, app)
	return ds, err
}

func (Store) Document(ctx context.Context, id uuid.UUID) (Document, error) {
	var d Document
	err := db.Tx(ctx).GetContext(ctx, &d, `SELECT `+docColumns+` FROM document d WHERE d.id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return d, contract.NotFound()
	}
	return d, err
}

func (Store) LiveCounts(ctx context.Context, app uuid.UUID, survey *uuid.UUID) (map[string]int, error) {
	var rows []struct {
		Type  string `db:"type"`
		Count int    `db:"count"`
	}
	err := db.Tx(ctx).SelectContext(ctx, &rows, `SELECT d.type, count(*) AS count FROM document d
		WHERE d.application_id = $1 AND d.survey_id IS NOT DISTINCT FROM $2 AND d.removed_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM document n WHERE n.replaces_id = d.id) GROUP BY d.type`, app, survey)
	out := map[string]int{}
	for _, r := range rows {
		out[r.Type] = r.Count
	}
	return out, err
}

func (Store) Add(ctx context.Context, d Document, metadata map[string]any, by uuid.UUID) error {
	meta, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	_, err = db.Tx(ctx).ExecContext(ctx, `INSERT INTO document (id, school_id, application_id, survey_id, type, storage_key,
		mime_type, size_bytes, sha256, uploaded_by, source, taken_at, reading_id, metadata, replaces_id, caption, sort_no)
		VALUES ($1, current_school(), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15,
		coalesce($16, (SELECT coalesce(max(sort_no), 0) + 1 FROM document WHERE application_id = $2 AND type = $4)))`,
		d.ID, d.AppID, d.SurveyID, d.Type, d.StorageKey, d.Mime, d.Size, d.SHA256, by, d.Source, d.TakenAt, d.ReadingID,
		meta, d.ReplacesID, d.Caption, nullableSort(d))
	return err
}

func nullableSort(d Document) *int {
	if d.SortNo == 0 {
		return nil
	}
	return &d.SortNo
}

func (Store) Change(ctx context.Context, id uuid.UUID, caption *string, sortNo *int, remove bool) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `UPDATE document SET caption = CASE WHEN $2::boolean THEN $3 ELSE caption END,
		sort_no = coalesce($4, sort_no), removed_at = CASE WHEN $5 THEN now() ELSE removed_at END WHERE id = $1`,
		id, caption != nil, nilIfEmpty(caption), sortNo, remove)
	return err
}

func nilIfEmpty(s *string) *string {
	if s == nil || *s == "" {
		return nil
	}
	return s
}

func (Store) SetPreview(ctx context.Context, id uuid.UUID, key string) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `UPDATE document SET preview_key = $2 WHERE id = $1`, id, key)
	return err
}

func (Store) SetReview(ctx context.Context, id uuid.UUID, status string) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `UPDATE document SET review_status = $2 WHERE id = $1`, id, status)
	return err
}

type Hint struct {
	DocumentID        uuid.UUID `db:"document_id" json:"document_id"`
	MetresFromHome    *float64  `db:"metres_from_home" json:"metres_from_home"`
	NotTakenInApp     bool      `db:"not_taken_in_app" json:"not_taken_in_app"`
	FileUsedElsewhere bool      `db:"file_used_elsewhere" json:"file_used_elsewhere"`
}

func (Store) Hints(ctx context.Context, app uuid.UUID) ([]Hint, error) {
	hs := []Hint{}
	err := db.Tx(ctx).SelectContext(ctx, &hs, `SELECT document_id, metres_from_home, not_taken_in_app, file_used_elsewhere
		FROM evidence_hint WHERE application_id = $1`, app)
	return hs, err
}

func (Store) Referenced(ctx context.Context, keys []string) (map[string]bool, error) {
	var found []string
	err := db.Tx(ctx).SelectContext(ctx, &found, `SELECT storage_key FROM document WHERE storage_key = ANY($1)`, pq.Array(keys))
	out := make(map[string]bool, len(found))
	for _, k := range found {
		out[k] = true
	}
	return out, err
}
