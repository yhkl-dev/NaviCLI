package ui

import (
	"errors"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/wildeyedskies/go-mpv/mpv"
	"github.com/yhkl-dev/NaviCLI/domain"
)

// newListTestApp builds an App with just enough wiring for the list-model
// functions (showList/applyPlaylist/clearSearch) to run off the event loop.
func newListTestApp() *App {
	return &App{
		tviewApp:    tview.NewApplication(),
		pageSize:    20,
		sortMode:    1, // Title, like NewApp
		state:       domain.NewPlayerState(),
		searchInput: tview.NewInputField(),
		songTable:   tview.NewTable(),
	}
}

func TestOpenPlaylistKeepsOrder(t *testing.T) {
	a := newListTestApp()
	pl := domain.Playlist{ID: "pl1", Name: "Road Trip", SongCount: 3}
	// Deliberately unsorted source: a playlist plays top to bottom.
	songs := []domain.Song{
		{ID: "3", Title: "C", Album: "Z"},
		{ID: "1", Title: "A", Album: "Y"},
		{ID: "2", Title: "B", Album: "X"},
	}

	a.applyPlaylist(&pl, songs)

	if a.sortMode != len(sortModes)-1 {
		t.Fatalf("opening a playlist must select the Default sort mode, got %d", a.sortMode)
	}
	if len(a.totalSongs) != 3 || a.totalSongs[0].ID != "3" || a.totalSongs[2].ID != "2" {
		t.Fatalf("playlist order not preserved: %+v", a.totalSongs)
	}
	if a.playlist == nil || a.playlist.ID != "pl1" {
		t.Fatal("playlist not recorded for the title bar")
	}

	// Shuffle to Random, then back to Default: the source order must survive
	// untouched because sorting works on a derived copy.
	a.sortMode = 0 // Random
	a.refreshList()

	a.sortMode = len(sortModes) - 1 // Default
	a.refreshList()

	for i, s := range songs {
		if a.totalSongs[i].ID != s.ID {
			t.Fatalf("Default did not restore playlist order: %+v", a.totalSongs)
		}
	}
}

func TestClosePlaylistUsesLatestLibrary(t *testing.T) {
	a := newListTestApp()

	a.installLibrary([]domain.Song{{ID: "l1", Title: "Old"}})
	if len(a.totalSongs) != 1 {
		t.Fatalf("initial library not shown: %+v", a.totalSongs)
	}

	pl := domain.Playlist{ID: "pl1", Name: "Mix"}
	a.applyPlaylist(&pl, []domain.Song{{ID: "p1", Title: "Pl"}, {ID: "p2", Title: "Qa"}})

	// A library refresh lands while the playlist is on screen: it must be
	// recorded but not clobber the displayed playlist. (This is what the old
	// pendingSongs snapshot papered over for searches.)
	fresh := []domain.Song{{ID: "n1", Title: "New"}, {ID: "n2", Title: "Zzz"}}
	a.installLibrary(fresh)
	if a.playlist == nil {
		t.Fatal("library refresh clobbered the open playlist")
	}
	if len(a.totalSongs) != 2 || a.totalSongs[0].ID != "p1" {
		t.Fatalf("playlist display changed under refresh: %+v", a.totalSongs)
	}

	// Closing the playlist shows the latest library, back on page 1.
	a.currentPage = 3
	a.returnToLibrary()

	if a.playlist != nil || a.isSearchMode {
		t.Fatal("playlist state not cleared")
	}
	if a.currentPage != 1 {
		t.Fatalf("page not reset: %d", a.currentPage)
	}
	if len(a.totalSongs) != 2 || a.totalSongs[0].ID != "n1" || a.totalSongs[1].ID != "n2" {
		t.Fatalf("latest library not shown after close: %+v", a.totalSongs)
	}
}

func TestClearSearchReturnsToLibrary(t *testing.T) {
	a := newListTestApp()

	lib := []domain.Song{{ID: "l1", Title: "Alpha"}, {ID: "l2", Title: "Beta"}}
	a.installLibrary(lib)

	// A search lands: results replace the library on screen.
	results := []domain.Song{{ID: "s2", Title: "Yan"}, {ID: "s1", Title: "Zed"}}
	a.isSearchMode = true
	a.searchSeq = 7
	a.applySearchResult(7, results)
	if len(a.totalSongs) != 2 || a.totalSongs[0].ID != "s2" {
		t.Fatalf("search results not shown: %+v", a.totalSongs)
	}

	a.clearSearch()

	if a.isSearchMode {
		t.Fatal("search mode not cleared")
	}
	if a.playlist != nil {
		t.Fatal("playlist state must stay clear")
	}
	// The library comes back sorted under the current mode (Title), and it
	// is the live librarySongs, not a pre-search snapshot.
	if len(a.totalSongs) != 2 || a.totalSongs[0].ID != "l1" || a.totalSongs[1].ID != "l2" {
		t.Fatalf("library not restored: %+v", a.totalSongs)
	}
}

// TestSearchInputReceivesBoundRunes guards the fix for bound runes being
// swallowed by the global input handler before the search box sees them
// (e.g. typing "L" in a query used to open the playlist modal). 'L', 'n'
// and 's' are direct bindings; 'g' is the pending key of the gg sequence,
// consumed on its own; 'a' (now the albums binding) must also reach the
// search box while it has focus.
func TestSearchInputReceivesBoundRunes(t *testing.T) {
	a := newListTestApp()
	a.keyBindings = NewKeyBindingManager()
	a.setupInputHandlers()
	a.tviewApp.SetFocus(a.searchInput)

	capture := a.tviewApp.GetInputCapture()
	for _, r := range []rune{'L', 'n', 's', 'g', 'a'} {
		if capture(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)) == nil {
			t.Fatalf("rune %q consumed before reaching the search box", r)
		}
	}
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
