package ui

import (
	"errors"
	"testing"

	"github.com/rivo/tview"
	"github.com/wildeyedskies/go-mpv/mpv"
	"github.com/yhkl-dev/NaviCLI/domain"
)

func TestClearSearchPrefersPendingRefresh(t *testing.T) {
	newTestApp := func() *App {
		return &App{
			pageSize:    20,
			sortMode:    1, // Title
			state:       domain.NewPlayerState(),
			searchInput: tview.NewInputField(),
			songTable:   tview.NewTable(),
		}
	}

	// A refresh that landed during the search must win over the pre-search
	// snapshot: on a first run (no cache) the snapshot can be empty because
	// the library had not finished loading when the search started.
	t.Run("pending refresh applied and sorted", func(t *testing.T) {
		a := newTestApp()
		a.isSearchMode = true
		a.originalSongs = []domain.Song{{ID: "old", Title: "Old"}}
		a.pendingSongs = []domain.Song{
			{ID: "3", Title: "C"},
			{ID: "1", Title: "A"},
			{ID: "2", Title: "B"},
		}

		a.clearSearch()

		if len(a.totalSongs) != 3 || a.totalSongs[0].Title != "A" || a.totalSongs[2].Title != "C" {
			t.Fatalf("pending refresh not applied+sorted: %+v", a.totalSongs)
		}
		if a.pendingSongs != nil || a.originalSongs != nil || a.isSearchMode {
			t.Fatal("search state not fully reset")
		}
		if a.currentPage != 1 || a.totalPages != 1 {
			t.Fatalf("page not reset: %d/%d", a.currentPage, a.totalPages)
		}
	})

	t.Run("falls back to original snapshot", func(t *testing.T) {
		a := newTestApp()
		a.isSearchMode = true
		a.originalSongs = []domain.Song{{ID: "1", Title: "Original"}}

		a.clearSearch()

		if len(a.totalSongs) != 1 || a.totalSongs[0].ID != "1" {
			t.Fatalf("snapshot not restored: %+v", a.totalSongs)
		}
		if a.pendingSongs != nil {
			t.Fatal("pendingSongs must be cleared")
		}
	})
}

// stubPlayer is the minimum player.Player implementation for unit tests.
type stubPlayer struct {
	loaded bool
	err    error
}

func (s *stubPlayer) Play(url string) error                  { return nil }
func (s *stubPlayer) Pause() error                           { return nil }
func (s *stubPlayer) Stop() error                            { return nil }
func (s *stubPlayer) GetProgress() (float64, float64, error) { return 0, 0, nil }
func (s *stubPlayer) GetVolume() (float64, error)            { return 0, nil }
func (s *stubPlayer) SetVolume(volume float64) error         { return nil }
func (s *stubPlayer) Seek(seconds float64) error             { return nil }
func (s *stubPlayer) IsPaused() (bool, error)                { return false, nil }
func (s *stubPlayer) IsSongLoaded() (bool, error)            { return s.loaded, s.err }
func (s *stubPlayer) Cleanup()                               {}

func (s *stubPlayer) EventChannel() <-chan *mpv.Event {
	ch := make(chan *mpv.Event)
	close(ch)
	return ch
}

func TestDetectDeadPlayback(t *testing.T) {
	p := &stubPlayer{loaded: true}
	a := &App{player: p}

	for i := 0; i < 5; i++ {
		if a.detectDeadPlayback() {
			t.Fatal("loaded song must not be flagged dead")
		}
	}

	// A dead stream: idle on three consecutive ticks, not before.
	p.loaded = false
	if a.detectDeadPlayback() {
		t.Fatal("first idle tick must not flag dead (track transitions are brief)")
	}
	if a.detectDeadPlayback() {
		t.Fatal("second idle tick must not flag dead")
	}
	if !a.detectDeadPlayback() {
		t.Fatal("third consecutive idle tick must flag dead")
	}

	// A song loading again resets the streak.
	p.loaded = true
	if a.detectDeadPlayback() {
		t.Fatal("song loaded again: streak must reset, not flag")
	}

	// Query errors are conservative: never flag dead on an unreadable player.
	p.loaded = false
	p.err = errors.New("mpv gone")
	if a.detectDeadPlayback() {
		t.Fatal("player error must not flag dead")
	}
}

func TestGetCurrentPageData(t *testing.T) {
	a := &App{pageSize: 20}
	a.totalSongs = make([]domain.Song, 45)

	// Normal page: page 3 of 45 songs (page size 20) holds the last 5.
	a.currentPage = 3
	if got := a.getCurrentPageData(); len(got) != 5 {
		t.Fatalf("page 3: got %d songs, want 5", len(got))
	}

	// Page 0 is reachable via goToLastPage before the library has loaded
	// (totalPages starts at 0). It must clamp to the first page instead of
	// panicking on a negative slice index.
	a.currentPage = 0
	if got := a.getCurrentPageData(); len(got) != 20 {
		t.Fatalf("page 0: got %d songs, want 20", len(got))
	}

	a.currentPage = -3
	if got := a.getCurrentPageData(); len(got) != 20 {
		t.Fatalf("page -3: got %d songs, want 20", len(got))
	}

	// A page beyond the data yields an empty slice, not a panic.
	a.totalSongs = make([]domain.Song, 5)
	a.currentPage = 9
	if got := a.getCurrentPageData(); len(got) != 0 {
		t.Fatalf("page past end: got %d songs, want 0", len(got))
	}
}

func TestPlayNextSongStopsAtEndOfLibrary(t *testing.T) {
	a := &App{repeatMode: repeatOff}
	a.totalSongs = []domain.Song{{ID: "1"}, {ID: "2"}}

	// Simulate the last song playing: END_FILE arrives, repeat is off, and
	// playback must stop cleanly instead of leaving the UI claiming
	// PLAYING (which the dead-stream detector would relabel as a failure).
	a.state = domain.NewPlayerState()
	a.state.SetCurrentSong(&a.totalSongs[1], 1)
	a.state.SetPlaying(true)

	a.playNextSong()

	_, idx, playing, _ := a.state.GetState()
	if playing {
		t.Fatal("end of library must clear playing state")
	}
	if idx != -1 {
		t.Fatalf("end of library must clear current song, got index %d", idx)
	}
}

func TestApplySearchResultIgnoresStale(t *testing.T) {
	a := &App{
		tviewApp:    tview.NewApplication(),
		pageSize:    20,
		sortMode:    1,
		state:       domain.NewPlayerState(),
		searchInput: tview.NewInputField(),
		songTable:   tview.NewTable(),
	}
	a.totalSongs = []domain.Song{{ID: "orig", Title: "Orig"}}

	// A response after clearSearch (isSearchMode false) must not clobber.
	a.searchSeq = 5
	a.applySearchResult(5, []domain.Song{{ID: "late", Title: "Late"}})
	if len(a.totalSongs) != 1 || a.totalSongs[0].ID != "orig" {
		t.Fatalf("stale result applied after clear: %+v", a.totalSongs)
	}

	// An older request must not clobber a newer active search.
	a.isSearchMode = true
	a.searchSeq = 6
	a.applySearchResult(5, []domain.Song{{ID: "old", Title: "Old"}})
	if len(a.totalSongs) != 1 || a.totalSongs[0].ID != "orig" {
		t.Fatalf("older search result applied: %+v", a.totalSongs)
	}

	a.applySearchResult(6, []domain.Song{{ID: "new", Title: "New"}})
	if len(a.totalSongs) != 1 || a.totalSongs[0].ID != "new" {
		t.Fatalf("current search result not applied: %+v", a.totalSongs)
	}
}
