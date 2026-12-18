package evidence

import (
	"testing"
	"time"

	"schoolaid/internal/platform/files"
)

func TestOrphansAreOldAndUnreferenced(t *testing.T) {
	now := time.Now()
	old, fresh := now.Add(-48*time.Hour), now.Add(-time.Hour)
	batch := []files.Object{
		{Key: "s/a/kept", Modified: old},
		{Key: "s/a/kept.preview.jpg", Modified: old},
		{Key: "s/a/orphan", Modified: old},
		{Key: "s/a/orphan.preview.jpg", Modified: old},
		{Key: "s/a/still-uploading", Modified: fresh},
	}
	got := orphansOf(batch, map[string]bool{"s/a/kept": true}, now.Add(-24*time.Hour))
	want := []string{"s/a/orphan", "s/a/orphan.preview.jpg"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %v, want %v", got, want)
	}
}
