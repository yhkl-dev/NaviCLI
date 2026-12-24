package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/yhkl-dev/NaviCLI/config"
	"github.com/yhkl-dev/NaviCLI/domain"
)

// newHomepageTestApp builds the full widget tree off-screen. createHomepage
// registers key bindings, so keyBindings must exist first.
func newHomepageTestApp() *App {
	a := newListTestApp()
	a.keyBindings = NewKeyBindingManager()
	a.createHomepage()
	return a
}

// activePage reports which right-panel page is showing. This tview version's
// Pages has no GetCurrentPage, so isActive mirrors the page state.
func activePage(a *App) string {
	if a.playlistView.IsActive() {
		return "playlists"
	}
	return "songs"
}

func TestShowPlaylistsTogglesPage(t *testing.T) {
	a := newHomepageTestApp()

	a.showPlaylists()
	if activePage(a) != "playlists" {
		t.Fatal("showPlaylists did not switch to the playlists page")
	}

	a.showPlaylists()
	if activePage(a) != "songs" {
		t.Fatal("second showPlaylists did not return to the songs page")
	}
}

func TestPlaylistViewKeyRouting(t *testing.T) {
	a := newHomepageTestApp()
	pv := a.playlistView

	// '/' leaves the playlists page and focuses the search box.
	a.showPlaylists()
	if ev := pv.HandleKey(tcell.NewEventKey(tcell.KeyRune, '/', tcell.ModNone)); ev != nil {
		t.Fatalf("'/' should be consumed, got %v", ev)
	}
	if activePage(a) != "songs" {
		t.Fatal("'/' did not return to the songs page")
	}
	if a.tviewApp.GetFocus() != a.searchInput {
		t.Fatal("'/' did not focus the search input")
	}

	// Tab leaves the playlists page.
	a.showPlaylists()
	if ev := pv.HandleKey(tcell.NewEventKey(tcell.KeyTab, 0, tcell.ModNone)); ev != nil {
		t.Fatalf("Tab should be consumed, got %v", ev)
	}
	if activePage(a) != "songs" {
		t.Fatal("Tab did not return to the songs page")
	}

	// 'j' becomes Down and stays on the playlists page.
	a.showPlaylists()
	ev := pv.HandleKey(tcell.NewEventKey(tcell.KeyRune, 'j', tcell.ModNone))
	if ev == nil || ev.Key() != tcell.KeyDown {
		t.Fatalf("'j' should map to Down, got %v", ev)
	}
	if activePage(a) != "playlists" {
		t.Fatal("'j' must not leave the playlists page")
	}
}

func TestTabStripHighlightsActiveTab(t *testing.T) {
	a := newHomepageTestApp()

	libraryTab := "[" + tagAccent + "::b]Library[-:-:-]"
	if !strings.Contains(a.tabStrip(), libraryTab) {
		t.Fatalf("Library tab not highlighted on the library view: %q", a.tabStrip())
	}

	pl := domain.Playlist{ID: "pl1", Name: "Road Trip"}
	a.applyPlaylist(&pl, []domain.Song{{ID: "1", Title: "A"}})

	playlistsTab := "[" + tagAccent + "::b]Playlists[-:-:-]"
	strip := a.tabStrip()
	if !strings.Contains(strip, playlistsTab) {
		t.Fatalf("Playlists tab not highlighted with a playlist open: %q", strip)
	}
	if strings.Contains(strip, libraryTab) {
		t.Fatalf("Library tab still highlighted: %q", strip)
	}
	if !strings.Contains(a.contextLabel(), "Road Trip") {
		t.Fatalf("context label missing playlist name: %q", a.contextLabel())
	}
}

func TestSearchResultKeepsFocusOnPlaylistsPage(t *testing.T) {
	a := newHomepageTestApp()
	a.isSearchMode = true
	a.searchSeq = 1
	a.showPlaylists()

	a.applySearchResult(1, []domain.Song{{ID: "s1", Title: "S"}})

	if a.tviewApp.GetFocus() != a.playlistView.list {
		t.Fatal("search result must not steal focus from the playlists page")
	}
}

func TestSearchResultFocusesSongTableOnSongsPage(t *testing.T) {
	a := newHomepageTestApp()
	a.isSearchMode = true
	a.searchSeq = 1

	a.applySearchResult(1, []domain.Song{{ID: "s1", Title: "S"}})

	if a.tviewApp.GetFocus() != a.songTable {
		t.Fatal("search result on the songs page must focus the song table")
	}
}

func TestLoadWithoutLibraryShowsPlaceholder(t *testing.T) {
	a := newHomepageTestApp()
	// No library is wired in tests; Show must not panic.
	a.showPlaylists()

	main, _ := a.playlistView.list.GetItemText(0)
	if main != "No server" {
		t.Fatalf("expected placeholder row, got %q", main)
	}
}

func TestRenderMarksOpenPlaylistAndOwner(t *testing.T) {
	a := newHomepageTestApp()
	a.cfg = &config.Config{}
	a.cfg.Server.Username = "me"

	open := domain.Playlist{ID: "pl1", Name: "Road Trip", SongCount: 3, Duration: 600}
	other := domain.Playlist{ID: "pl2", Name: "Gym", Owner: "other", SongCount: 2, Duration: 300}
	a.playlistView.playlists = []domain.Playlist{open, other}
	a.playlistView.loaded = true
	a.playlist = &domain.Playlist{ID: "pl1"}

	a.playlistView.render()

	main1, _ := a.playlistView.list.GetItemText(0)
	if !strings.HasPrefix(main1, "▶ ") {
		t.Fatalf("open playlist not marked: %q", main1)
	}
	_, sub2 := a.playlistView.list.GetItemText(1)
	if !strings.Contains(sub2, " · other") {
		t.Fatalf("foreign owner not shown: %q", sub2)
	}
}
