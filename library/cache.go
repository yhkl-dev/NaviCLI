package library

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/yhkl-dev/NaviCLI/domain"
)

const cacheVersion = 1

// songCache persists the full song list between runs so startup is instant:
// the cached list is shown immediately and a background refresh replaces it
// when the server responds. A missing, corrupt, or outdated file is simply a
// cache miss — never fatal.
type songCache struct {
	dir string
}

func newSongCache() *songCache {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil
	}
	dir = filepath.Join(dir, "navicli")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("library cache dir: %v", err)
		return nil
	}
	return &songCache{dir: dir}
}

type cacheFile struct {
	Version int           `json:"v"`
	Fetched int64         `json:"fetchedAt"`
	Songs   []domain.Song `json:"songs"`
}

func (c *songCache) path() string { return filepath.Join(c.dir, "library.json") }

// load returns the cached songs, or nil on any miss (no file, corrupt JSON,
// version mismatch, empty list).
func (c *songCache) load() []domain.Song {
	if c == nil {
		return nil
	}
	data, err := os.ReadFile(c.path())
	if err != nil {
		return nil
	}
	var cf cacheFile
	if err := json.Unmarshal(data, &cf); err != nil {
		return nil
	}
	if cf.Version != cacheVersion || len(cf.Songs) == 0 {
		return nil
	}
	return cf.Songs
}

// save writes songs atomically (temp file + rename) so a crash mid-write
// cannot leave a truncated library behind. A nil cache or empty list is a
// no-op: an empty library is more likely a server hiccup than the truth.
func (c *songCache) save(songs []domain.Song) {
	if c == nil || len(songs) == 0 {
		return
	}
	data, err := json.Marshal(cacheFile{
		Version: cacheVersion,
		Fetched: time.Now().Unix(),
		Songs:   songs,
	})
	if err != nil {
		log.Printf("library cache marshal: %v", err)
		return
	}
	tmp := c.path() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		log.Printf("library cache write: %v", err)
		return
	}
	if err := os.Rename(tmp, c.path()); err != nil {
		log.Printf("library cache rename: %v", err)
	}
}
