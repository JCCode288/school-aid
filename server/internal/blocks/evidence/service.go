package evidence

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/disintegration/imaging"
	"github.com/google/uuid"
	"github.com/riverqueue/river"
	_ "golang.org/x/image/webp"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
	"schoolaid/internal/platform/files"
)

type Jobs interface {
	Add(ctx context.Context, args river.JobArgs) error
}

type Service struct {
	store Store
	files files.Store
	jobs  Jobs
	bus   contract.Bus
}

func NewService(store files.Store, jobs Jobs, bus contract.Bus) *Service {
	return &Service{files: store, jobs: jobs, bus: bus}
}

func (s *Service) Kinds(ctx context.Context, required []string) (any, error) {
	ks, err := s.store.Kinds(ctx, false)
	if err != nil {
		return nil, err
	}
	for i := range ks {
		ks[i].Required = slices.Contains(required, ks[i].Code)
	}
	return ks, nil
}

func (s *Service) AllKinds(ctx context.Context) ([]Kind, error) { return s.store.Kinds(ctx, true) }

func (s *Service) SaveKind(ctx context.Context, actor contract.Actor, k Kind, create bool) error {
	if err := CheckKind(k); err != nil {
		return err
	}
	if k.QuickCaptions == nil {
		k.QuickCaptions = []string{}
	}
	if err := s.store.SaveKind(ctx, k, create); err != nil {
		return err
	}
	return s.bus.Publish(ctx, contract.SchoolNoted{ActorID: actor.UserID, Action: "SETTING", Subject: "evidence_type.save",
		Detail: map[string]any{"code": k.Code, "max_files": k.MaxFiles, "is_active": k.IsActive}})
}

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

func (s *Service) canRead(ctx context.Context, actor contract.Actor, d Document) error {
	if _, err := s.access(ctx, actor, "APPLICATION_READ", d.AppID); err == nil {
		return nil
	}
	if d.SurveyID != nil {
		_, err := s.access(ctx, actor, "VISIT_RECORD", d.AppID)
		return err
	}
	return contract.NotFound()
}

type Album struct {
	Documents []Document `json:"documents"`
	Hints     []Hint     `json:"hints"`
}

func (s *Service) Album(ctx context.Context, actor contract.Actor, app uuid.UUID) (Album, error) {
	if _, err := s.access(ctx, actor, "APPLICATION_READ", app); err != nil {
		return Album{}, err
	}
	ds, err := s.store.Documents(ctx, app)
	if err != nil {
		return Album{}, err
	}
	var hs []Hint
	if actor.IsStaff {
		if hs, err = s.store.Hints(ctx, app); err != nil {
			return Album{}, err
		}
	}
	if hs == nil {
		hs = []Hint{}
	}
	return Album{Documents: ds, Hints: hs}, nil
}

type AddInput struct {
	ID         uuid.UUID
	App        uuid.UUID
	SurveyID   *uuid.UUID
	Type       string
	Caption    *string
	ReplacesID *uuid.UUID
	Source     string
	TakenAt    *string
	ReadingID  *uuid.UUID
	FileName   string
	Body       io.Reader
}

func (s *Service) AddByFamily(ctx context.Context, actor contract.Actor, in AddInput) (Document, error) {
	a, err := s.access(ctx, actor, "APPLICATION_FILL", in.App)
	if err != nil {
		return Document{}, err
	}
	if a.Status != "DRAFT" && a.Status != "REVISION" {
		return Document{}, contract.Conflict("application_locked")
	}
	if in.Type == "SURVEY_PHOTO" {
		return Document{}, contract.Invalid("value_not_allowed", "type")
	}
	return s.Add(ctx, actor, in)
}

func (s *Service) Add(ctx context.Context, actor contract.Actor, in AddInput) (Document, error) {
	if existing, err := s.store.Document(ctx, in.ID); err == nil {
		if existing.AppID == in.App && existing.Type == in.Type {
			return existing, nil
		}
		return Document{}, contract.Conflict("id_reused")
	}
	kinds, err := s.store.Kinds(ctx, true)
	if err != nil {
		return Document{}, err
	}
	byCode := map[string]Kind{}
	for _, k := range kinds {
		byCode[k.Code] = k
	}
	kind, ok := byCode[in.Type]
	if !ok || !kind.IsActive {
		return Document{}, contract.Invalid("evidence_type_unknown", "type")
	}
	if err := CheckCaption(kind, in.Caption); err != nil {
		return Document{}, err
	}
	if in.ReplacesID != nil {
		old, err := s.store.Document(ctx, *in.ReplacesID)
		if err != nil || old.AppID != in.App || old.Type != in.Type || old.ReplacedBy != nil || old.RemovedAt != nil {
			return Document{}, contract.Invalid("retake_target_invalid", "replaces_id")
		}
	}
	live, err := s.store.LiveCounts(ctx, in.App, in.SurveyID)
	if err != nil {
		return Document{}, err
	}
	if err := CheckLimit(kind, byCode, live, in.ReplacesID != nil); err != nil {
		return Document{}, err
	}
	tmp, size, sum, head, err := spool(in.Body)
	if err != nil {
		return Document{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	mime, err := Sniff(head)
	if err != nil {
		return Document{}, err
	}
	if !Accepts(kind, mime) {
		return Document{}, contract.Invalid("file_type_not_allowed", "file")
	}
	key := fmt.Sprintf("%s/%s/%s", actor.SchoolID, in.App, in.ID)
	if err := s.files.Put(ctx, key, tmp, size, mime); err != nil {
		return Document{}, err
	}
	source := "FILE"
	if in.Source == "CAMERA" {
		source = "CAMERA"
	}
	d := Document{ID: in.ID, AppID: in.App, SurveyID: in.SurveyID, Type: in.Type, StorageKey: key, Mime: mime, Size: size,
		SHA256: sum, Source: source, ReadingID: in.ReadingID, ReplacesID: in.ReplacesID, Caption: nilIfEmpty(in.Caption)}
	meta := map[string]any{"name": in.FileName, "taken_at_device": in.TakenAt}
	if err := s.store.Add(ctx, d, meta, actor.UserID); err != nil {
		return Document{}, err
	}
	if mime != "application/pdf" {
		if err := s.jobs.Add(ctx, PreviewArgs{SchoolID: actor.SchoolID, DocumentID: d.ID}); err != nil {
			return Document{}, err
		}
	}
	return s.store.Document(ctx, d.ID)
}

func spool(r io.Reader) (*os.File, int64, []byte, []byte, error) {
	tmp, err := os.CreateTemp("", "upload-*")
	if err != nil {
		return nil, 0, nil, nil, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, MaxFileBytes+1))
	if err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return nil, 0, nil, nil, err
	}
	if n == 0 {
		tmp.Close()
		os.Remove(tmp.Name())
		return nil, 0, nil, nil, contract.Invalid("file_empty", "file")
	}
	if n > MaxFileBytes {
		tmp.Close()
		os.Remove(tmp.Name())
		return nil, 0, nil, nil, contract.Invalid("file_too_large", "file")
	}
	head := make([]byte, 512)
	if _, err := tmp.ReadAt(head, 0); err != nil && err != io.EOF {
		return nil, 0, nil, nil, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return nil, 0, nil, nil, err
	}
	return tmp, n, h.Sum(nil), head, nil
}

type Change struct {
	Caption *string `json:"caption"`
	SortNo  *int    `json:"sort_no"`
	Remove  bool    `json:"remove"`
}

func (s *Service) Change(ctx context.Context, actor contract.Actor, id uuid.UUID, ch Change) error {
	d, err := s.store.Document(ctx, id)
	if err != nil {
		return err
	}
	right := "APPLICATION_FILL"
	if d.SurveyID != nil {
		right = "VISIT_RECORD"
	}
	if _, err := s.access(ctx, actor, right, d.AppID); err != nil {
		return err
	}
	if ch.Caption != nil {
		kinds, err := s.store.Kinds(ctx, true)
		if err != nil {
			return err
		}
		for _, k := range kinds {
			if k.Code == d.Type {
				if err := CheckCaption(k, ch.Caption); err != nil {
					return err
				}
			}
		}
	}
	return s.store.Change(ctx, id, ch.Caption, ch.SortNo, ch.Remove)
}

func (s *Service) Review(ctx context.Context, id uuid.UUID, status string) error {
	if status != "ACCEPTED" && status != "REJECTED" && status != "PENDING" {
		return contract.Invalid("value_not_allowed", "review_status")
	}
	return s.store.SetReview(ctx, id, status)
}

type Opened struct {
	Body io.ReadCloser
	Mime string
}

func (s *Service) Open(ctx context.Context, actor contract.Actor, id uuid.UUID, preview bool) (Opened, error) {
	d, err := s.store.Document(ctx, id)
	if err != nil {
		return Opened{}, err
	}
	if err := s.canRead(ctx, actor, d); err != nil {
		return Opened{}, err
	}
	key, mime := d.StorageKey, d.Mime
	if preview && d.PreviewKey != nil {
		key, mime = *d.PreviewKey, "image/jpeg"
	}
	if !preview && actor.IsStaff {
		if err := s.bus.Publish(ctx, contract.Noted{ApplicationID: d.AppID, ActorID: actor.UserID, Action: "VIEW",
			Reason: "Membuka file " + d.Type}); err != nil {
			return Opened{}, err
		}
	}
	body, err := s.files.Get(ctx, key)
	if err == files.ErrNotFound {
		return Opened{}, contract.NotFound()
	}
	return Opened{Body: body, Mime: mime}, err
}

func (s *Service) Summary(ctx context.Context, app uuid.UUID) (map[string]int, error) {
	return s.store.LiveCounts(ctx, app, nil)
}

type PreviewArgs struct {
	SchoolID   uuid.UUID `json:"school_id"`
	DocumentID uuid.UUID `json:"document_id"`
}

func (PreviewArgs) Kind() string { return "evidence_preview" }

type PreviewWorker struct {
	river.WorkerDefaults[PreviewArgs]
	Pool  *db.Pool
	Files files.Store
}

const previewSide = 640
const maxPixels = 60_000_000

func (w *PreviewWorker) Work(ctx context.Context, job *river.Job[PreviewArgs]) error {
	return w.Pool.InSchool(ctx, job.Args.SchoolID, func(ctx context.Context) error {
		var st Store
		d, err := st.Document(ctx, job.Args.DocumentID)
		if err != nil || d.PreviewKey != nil {
			return err
		}
		body, err := w.Files.Get(ctx, d.StorageKey)
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(body)
		body.Close()
		if err != nil {
			return err
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || cfg.Width*cfg.Height > maxPixels {
			slog.Warn("no preview for this file", "job", "evidence_preview")
			return nil
		}
		img, err := imaging.Decode(bytes.NewReader(raw), imaging.AutoOrientation(true))
		if err != nil {
			return nil
		}
		small := imaging.Fit(img, previewSide, previewSide, imaging.Lanczos)
		var out bytes.Buffer
		if err := jpeg.Encode(&out, small, &jpeg.Options{Quality: 75}); err != nil {
			return err
		}
		key := d.StorageKey + previewSuffix
		if err := w.Files.Put(ctx, key, bytes.NewReader(out.Bytes()), int64(out.Len()), "image/jpeg"); err != nil {
			return err
		}
		return st.SetPreview(ctx, d.ID, key)
	})
}

func (s *Service) AddByVisitor(ctx context.Context, actor contract.Actor, in AddInput) (Document, error) {
	a, err := s.access(ctx, actor, "VISIT_RECORD", in.App)
	if err != nil {
		return Document{}, err
	}
	if a.SurveyID == nil {
		return Document{}, contract.Conflict("visit_not_assigned")
	}
	in.SurveyID, in.Type = a.SurveyID, "SURVEY_PHOTO"
	return s.Add(ctx, actor, in)
}

const (
	sweepBatch    = 200
	previewSuffix = ".preview.jpg"
)

func orphansOf(batch []files.Object, referenced map[string]bool, olderThan time.Time) []string {
	var out []string
	for _, o := range batch {
		if o.Modified.Before(olderThan) && !referenced[strings.TrimSuffix(o.Key, previewSuffix)] {
			out = append(out, o.Key)
		}
	}
	return out
}

func (s *Service) SweepOrphans(ctx context.Context, school uuid.UUID, olderThan time.Time) (int, error) {
	objects, err := s.files.List(ctx, school.String()+"/")
	if err != nil {
		return 0, err
	}
	removed := 0
	for start := 0; start < len(objects); start += sweepBatch {
		batch := objects[start:min(start+sweepBatch, len(objects))]
		keys := make([]string, len(batch))
		for i, o := range batch {
			keys[i] = strings.TrimSuffix(o.Key, previewSuffix)
		}
		referenced, err := s.store.Referenced(ctx, keys)
		if err != nil {
			return removed, err
		}
		for _, key := range orphansOf(batch, referenced, olderThan) {
			if err := s.files.Delete(ctx, key); err != nil {
				return removed, err
			}
			removed++
		}
	}
	return removed, nil
}
