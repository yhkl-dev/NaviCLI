package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yhkl-dev/NaviCLI/domain"
)

func TestSongCacheRoundTrip(t *testing.T) {
	c := &songCache{dir: t.TempDir()}
	played := time.Now()
	songs := []domain.Song{
		{ID: "1", Title: "First", Album: "A", Duration: 180, Created: played},
		{ID: "2", Title: "Second", Played: &played},
	}

	c.save(songs)
	got := c.load()
	if len(got) != 2 {
		t.Fatalf("got %d songs, want 2", len(got))
	}
	if got[0].Title != "First" || got[1].ID != "2" {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	if got[1].Played == nil || !got[1].Played.Equal(played) {
		t.Fatalf("Played pointer lost: %+v", got[1].Played)
	}
	if got[0].Played != nil {
		t.Fatal("nil Played became non-nil")
	}
}

func TestSongCacheIgnoresCorruptFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "library.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &songCache{dir: dir}
	if got := c.load(); got != nil {
		t.Fatalf("corrupt cache should load as nil, got %d songs", len(got))
	}
}

func TestSongCacheIgnoresVersionMismatch(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "library.json"), []byte(`{"v":99,"songs":[{"ID":"1"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &songCache{dir: dir}
	if got := c.load(); got != nil {
		t.Fatalf("old-version cache should load as nil, got %d songs", len(got))
	}
}

func TestSongCacheIgnoresEmptyLibrary(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "library.json"), []byte(`{"v":1,"songs":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &songCache{dir: dir}
	if got := c.load(); got != nil {
		t.Fatal("empty cached library should load as nil")
	}
}

func TestSongCacheNilSafe(t *testing.T) {
	var c *songCache
	c.save([]domain.Song{{ID: "1"}}) // must not panic
	if got := c.load(); got != nil {
		t.Fatal("nil cache should load as nil")
	}
}

func TestSongCacheSaveReplacesAndLeavesNoTemp(t *testing.T) {
	dir := t.TempDir()
	c := &songCache{dir: dir}
	c.save([]domain.Song{{ID: "1", Title: "A"}})
	c.save([]domain.Song{{ID: "2", Title: "B"}})

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
	got := c.load()
	if len(got) != 1 || got[0].ID != "2" {
		t.Fatalf("latest save should win: %+v", got)
	}
}

func TestSongCacheKeyedByServerAndUser(t *testing.T) {
	dir := t.TempDir()
	alice := &songCache{dir: dir, name: cacheFileName("http://a:4533", "alice")}
	bob := &songCache{dir: dir, name: cacheFileName("http://a:4533", "bob")}

	alice.save([]domain.Song{{ID: "a"}})
	bob.save([]domain.Song{{ID: "b"}})

	if got := alice.load(); len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("alice cache: %+v", got)
	}
	if got := bob.load(); len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("bob cache: %+v", got)
	}
}

func TestSongCacheEmptySaveClearsStale(t *testing.T) {
	dir := t.TempDir()
	c := &songCache{dir: dir}
	c.save([]domain.Song{{ID: "1", Title: "Stale"}})
	c.save(nil)

	if got := c.load(); got != nil {
		t.Fatalf("empty save should clear stale cache, got %+v", got)
	}
}
