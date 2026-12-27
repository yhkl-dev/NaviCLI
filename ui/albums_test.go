package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/yhkl-dev/NaviCLI/domain"
)

// albumTestLibrary is the minimum library.Library for album tests: canned
// albums and tracks, and no cover URL (the fake has no network).
type albumTestLibrary struct {
	albums    []domain.Album
	songs     []domain.Song
	albumsErr error
	albumErr  error
}

func (f *albumTestLibrary) GetAllSongs() ([]domain.Song, error) { return nil, nil }
func (f *albumTestLibrary) SearchSongs(query string, limit int) ([]domain.Song, error) {
	return nil, nil
}
func (f *albumTestLibrary) GetPlaylists() ([]domain.Playlist, error)     { return nil, nil }
func (f *albumTestLibrary) GetPlaylist(id string) ([]domain.Song, error) { return nil, nil }
func (f *albumTestLibrary) GetAlbums() ([]domain.Album, error)           { return f.albums, f.albumsErr }
func (f *albumTestLibrary) GetAlbum(id string) ([]domain.Song, error)    { return f.songs, f.albumErr }
func (f *albumTestLibrary) GetPlayURL(songID string) string              { return "" }
func (f *albumTestLibrary) GetCoverArtURL(coverArtID string) string      { return "" }
func (f *albumTestLibrary) LoadSongsCached() ([]domain.Song, bool)       { return nil, false }
func (f *albumTestLibrary) SaveSongsCache(songs []domain.Song)           {}
func (f *albumTestLibrary) Ping() error                                  { return nil }

var albumFixtures = []domain.Album{
	{ID: "al1", Name: "Blue Train", Artist: "John Coltrane", SongCount: 2, CoverArt: "cv1"},
	{ID: "al2", Name: "Kind of Blue", Artist: "Miles Davis", SongCount: 5},
}

var albumSongs = []domain.Song{
	{ID: "s1", Title: "Blues Front", Album: "Blue Train", Artist: "John Coltrane", Track: 1},
	{ID: "s2", Title: "Blue Train", Album: "Blue Train", Artist: "John Coltrane", Track: 2},
}

// brailleMarker is a rendered-cover signal: metadata tags never contain
// braille characters, so its presence proves a cover rendering is on screen.
const brailleMarker = "⣿"

func TestAlbumViewShowLoadsAlbums(t *testing.T) {
	a := newHomepageTestApp()
	a.library = &albumTestLibrary{albums: albumFixtures}
	av := a.albumView

	av.Show()
	main, _ := av.list.GetItemText(0)
	if main != "Loading..." {
		t.Fatalf("expected Loading... row, got %q", main)
	}

	// The fetch callback needs the event loop; drive it directly, the way
	// the other ui tests drive applySearchResult/applyPlaylist.
	av.finishLoad(av.loadSeq, albumFixtures, nil)

	if av.list.GetItemCount() != 2 {
		t.Fatalf("want 2 album rows, got %d", av.list.GetItemCount())
	}
	main1, sub1 := av.list.GetItemText(0)
	if main1 != "  John Coltrane — Blue Train" {
		t.Fatalf("main text format wrong: %q", main1)
	}
	if sub1 != "2 songs" {
		t.Fatalf("secondary text wrong: %q", sub1)
	}
	main2, sub2 := av.list.GetItemText(1)
	if main2 != "  Miles Davis — Kind of Blue" || sub2 != "5 songs" {
		t.Fatalf("row 1 wrong: %q / %q", main2, sub2)
	}
}

func TestAlbumViewShowNoLibrary(t *testing.T) {
	a := newHomepageTestApp()
	av := a.albumView

	av.Show()
	main, _ := av.list.GetItemText(0)
	if main != "No server" {
		t.Fatalf("want No server row, got %q", main)
	}

	// Enter on the placeholder row is a no-op.
	av.openSelected(0, "", "", 0)
	if a.album != nil {
		t.Fatal("Enter on the placeholder row must be a no-op")
	}
}

func TestAlbumViewShowError(t *testing.T) {
	a := newHomepageTestApp()
	a.library = &albumTestLibrary{albumsErr: errors.New("boom")}
	av := a.albumView

	av.Show()
	av.finishLoad(av.loadSeq, nil, errors.New("boom"))

	if av.list.GetItemCount() != 1 {
		t.Fatalf("want single Failed row, got %d", av.list.GetItemCount())
	}
	main, _ := av.list.GetItemText(0)
	if !strings.HasPrefix(main, "Failed: ") {
		t.Fatalf("want Failed row, got %q", main)
	}
}

func TestAlbumSearchFiltersList(t *testing.T) {
	a := newHomepageTestApp()
	a.library = &albumTestLibrary{albums: albumFixtures, songs: albumSongs}
	av := a.albumView

	av.Show()
	av.finishLoad(av.loadSeq, albumFixtures, nil)
	if av.list.GetItemCount() != 2 {
		t.Fatalf("want 2 rows, got %d", av.list.GetItemCount())
	}

	// Typing filters live: artist match only, query trimmed and case-folded.
	av.applyFilter(" Miles ")
	if len(av.shown) != 1 || av.shown[0].Name != "Kind of Blue" {
		t.Fatalf("artist filter mismatch: %+v", av.shown)
	}
	main, _ := av.list.GetItemText(0)
	if main != "  Miles Davis — Kind of Blue" {
		t.Fatalf("filtered row wrong: %q", main)
	}

	// Name match works too.
	av.applyFilter("train")
	if len(av.shown) != 1 || av.shown[0].Name != "Blue Train" {
		t.Fatalf("name filter mismatch: %+v", av.shown)
	}

	// Open the filtered row: the shown index maps to the shown album, not
	// the unfiltered list position.
	av.openSelected(0, "", "", 0)
	av.finishOpenAlbum(av.openSeq, &av.shown[0], albumSongs, nil)
	if a.album == nil || a.album.Name != "Blue Train" {
		t.Fatalf("opened wrong album: %+v", a.album)
	}
}

func TestAlbumSearchNoMatches(t *testing.T) {
	a := newHomepageTestApp()
	a.library = &albumTestLibrary{albums: albumFixtures}
	av := a.albumView

	av.Show()
	av.finishLoad(av.loadSeq, albumFixtures, nil)

	av.applyFilter("zzz")
	if av.list.GetItemCount() != 1 {
		t.Fatalf("want single No matches row, got %d", av.list.GetItemCount())
	}
	main, _ := av.list.GetItemText(0)
	if main != "No matches" {
		t.Fatalf("want No matches row, got %q", main)
	}

	// Enter on the placeholder row is a no-op: shown is empty.
	av.openSelected(0, "", "", 0)
	if a.album != nil {
		t.Fatal("Enter on No matches must be a no-op")
	}
}

func TestAlbumSearchSlashFocusesInput(t *testing.T) {
	a := newHomepageTestApp()
	a.library = &albumTestLibrary{albums: albumFixtures}
	av := a.albumView

	av.Show()
	av.finishLoad(av.loadSeq, albumFixtures, nil)

	if ev := av.HandleKey(tcell.NewEventKey(tcell.KeyRune, '/', tcell.ModNone)); ev != nil {
		t.Fatalf("'/' should be consumed, got %v", ev)
	}
	if !av.IsActive() {
		t.Fatal("'/' must stay on the albums page")
	}
	if a.tviewApp.GetFocus() != av.searchInput {
		t.Fatal("'/' did not focus the album filter")
	}
}

func TestAlbumSearchEscapeClearsFilter(t *testing.T) {
	a := newHomepageTestApp()
	a.library = &albumTestLibrary{albums: albumFixtures}
	av := a.albumView

	av.Show()
	av.finishLoad(av.loadSeq, albumFixtures, nil)
	// Type through the real path: SetText fires changed → applyFilter, so
	// filter and input text stay in sync the way production keeps them.
	av.searchInput.SetText("train")
	if len(av.shown) != 1 {
		t.Fatalf("filter not applied through the input: %+v", av.shown)
	}

	// While the filter box has focus, ESC clears the filter and returns to
	// the list — it must not close the tab.
	a.tviewApp.SetFocus(av.searchInput)
	if ev := av.HandleKey(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone)); ev != nil {
		t.Fatalf("ESC should be consumed, got %v", ev)
	}
	if !av.IsActive() {
		t.Fatal("ESC in the filter box must not close the albums page")
	}
	if av.filter != "" || len(av.shown) != 2 {
		t.Fatalf("filter not cleared: %q / %+v", av.filter, av.shown)
	}
	if a.tviewApp.GetFocus() != av.list {
		t.Fatal("ESC did not return focus to the list")
	}

	// A second ESC (now on the list) closes the tab.
	if ev := av.HandleKey(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone)); ev != nil {
		t.Fatalf("ESC should be consumed, got %v", ev)
	}
	if av.IsActive() {
		t.Fatal("second ESC did not close the view")
	}
}

func TestAlbumViewEnterOpensAlbum(t *testing.T) {
	a := newHomepageTestApp()
	a.library = &albumTestLibrary{albums: albumFixtures, songs: albumSongs}
	av := a.albumView

	av.Show()
	av.finishLoad(av.loadSeq, albumFixtures, nil)

	av.openSelected(0, "", "", 0)
	if av.IsActive() {
		t.Fatal("openSelected must close the albums page")
	}
	av.finishOpenAlbum(av.openSeq, &albumFixtures[0], albumSongs, nil)

	if a.album == nil || a.album.ID != "al1" {
		t.Fatalf("album not recorded: %+v", a.album)
	}
	if a.currentKind() != listAlbum {
		t.Fatalf("kind = %v, want listAlbum", a.currentKind())
	}
	if a.sortMode != len(sortModes)-1 {
		t.Fatalf("sort mode = %d, want Default", a.sortMode)
	}
	// Album order must survive untouched: the UI plays top to bottom.
	if len(a.totalSongs) != 2 || a.totalSongs[0].ID != "s1" || a.totalSongs[1].ID != "s2" {
		t.Fatalf("album order not preserved: %+v", a.totalSongs)
	}
	if strip := a.tabStrip(); !strings.Contains(strip, "["+tagAccent+"::b]Albums[-:-:-]") {
		t.Fatalf("Albums tab not highlighted: %q", strip)
	}
	if !strings.Contains(a.contextLabel(), "Blue Train") {
		t.Fatalf("context label missing album name: %q", a.contextLabel())
	}
}

func TestAlbumViewEscapeCloses(t *testing.T) {
	a := newHomepageTestApp()
	a.library = &albumTestLibrary{albums: albumFixtures}
	av := a.albumView

	song := domain.Song{ID: "s1", Title: "So What", Artist: "Miles Davis"}
	a.state.SetCurrentSong(&song, 0)

	av.Show()
	if !av.IsActive() {
		t.Fatal("Show must activate the view")
	}
	if ev := av.HandleKey(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone)); ev != nil {
		t.Fatalf("ESC should be consumed, got %v", ev)
	}
	if av.IsActive() {
		t.Fatal("ESC did not close the view")
	}
	// Closing must put the real now-playing text back: the preview owns the
	// panel while the tab is open.
	if got := a.statusBar.GetText(false); !strings.Contains(got, "So What") {
		t.Fatalf("now-playing text not restored: %q", got)
	}
}

func TestAlbumViewTabGoesToPlaylists(t *testing.T) {
	a := newHomepageTestApp()
	av := a.albumView

	av.Show()
	if ev := av.HandleKey(tcell.NewEventKey(tcell.KeyTab, 0, tcell.ModNone)); ev != nil {
		t.Fatalf("Tab should be consumed, got %v", ev)
	}
	if !a.playlistView.IsActive() {
		t.Fatal("Tab from Albums must land on Playlists")
	}
	if av.IsActive() {
		t.Fatal("Albums page must be inactive after Tab")
	}
}

// TestTabCyclesThreeTabs walks the full Tab cycle: Library → Albums →
// Playlists → Library. The global capture only reaches the songs page (the
// modals intercept Tab themselves), so the first leg is the global binding.
func TestTabCyclesThreeTabs(t *testing.T) {
	a := newHomepageTestApp()
	tab := tcell.NewEventKey(tcell.KeyTab, 0, tcell.ModNone)

	// Library → Albums (global binding).
	if capture := a.tviewApp.GetInputCapture(); capture(tab) != nil {
		t.Fatal("Tab should be consumed on the songs page")
	}
	if !a.albumView.IsActive() {
		t.Fatal("Tab from the library must open Albums")
	}

	// Albums → Playlists (AlbumView.HandleKey).
	if ev := a.albumView.HandleKey(tab); ev != nil {
		t.Fatalf("Tab should be consumed on Albums, got %v", ev)
	}
	if !a.playlistView.IsActive() {
		t.Fatal("Tab from Albums must go to Playlists")
	}

	// Playlists → Library (PlaylistView.HandleKey closes to the songs page).
	if ev := a.playlistView.HandleKey(tab); ev != nil {
		t.Fatalf("Tab should be consumed on Playlists, got %v", ev)
	}
	if a.playlistView.IsActive() || a.albumView.IsActive() {
		t.Fatal("Tab from Playlists must return to the library")
	}
}

func TestAlbumViewAKeyToggles(t *testing.T) {
	a := newHomepageTestApp()

	a.showAlbums()
	if !a.albumView.IsActive() {
		t.Fatal("showAlbums did not open the view")
	}
	a.showAlbums()
	if a.albumView.IsActive() {
		t.Fatal("second showAlbums did not close the view")
	}
}

func TestAlbumViewPreviewTextOnly(t *testing.T) {
	a := newHomepageTestApp()
	a.library = &albumTestLibrary{albums: albumFixtures}
	av := a.albumView

	// albumFixtures[1] (Kind of Blue) has no CoverArt.
	av.albums = albumFixtures
	av.loaded = true
	av.render() // populate shown, the filtered view open/preview index into
	av.previewChanged(1, "", "", 0)

	got := a.statusBar.GetText(false)
	if !strings.Contains(got, "Miles Davis") || !strings.Contains(got, "Kind of Blue") {
		t.Fatalf("preview missing metadata: %q", got)
	}
	if strings.Contains(got, brailleMarker) {
		t.Fatalf("preview must be text-only without cover art: %q", got)
	}
}

func TestAlbumViewPreviewWithCachedCover(t *testing.T) {
	a := newHomepageTestApp()
	a.library = &albumTestLibrary{albums: albumFixtures}
	av := a.albumView
	av.isActive = true

	av.albums = albumFixtures
	av.loaded = true
	av.render() // populate shown, the filtered view open/preview index into
	coverText := "[#ff0000:#ff0000]" + brailleMarker + "[-:-:-]"
	cols := a.coverCols()
	av.storeCover("cv1", cols, coverText)

	av.previewChanged(0, "", "", 0)
	got := a.statusBar.GetText(false)
	if !strings.Contains(got, coverText) {
		t.Fatalf("cached cover not shown: %q", got)
	}
	if !strings.Contains(got, "John Coltrane") || !strings.Contains(got, "Blue Train") {
		t.Fatalf("metadata missing: %q", got)
	}

	// finishPreview with the current seq rebuilds from the cache.
	av.finishPreview(av.previewSeq, albumFixtures[0], cols)
	if got := a.statusBar.GetText(false); !strings.Contains(got, coverText) {
		t.Fatalf("finishPreview did not rebuild from cache: %q", got)
	}
}

func TestAlbumViewPreviewCacheMissTextFirst(t *testing.T) {
	a := newHomepageTestApp()
	a.library = &albumTestLibrary{albums: albumFixtures}
	av := a.albumView
	av.isActive = true

	av.albums = albumFixtures
	av.loaded = true
	av.render() // populate shown, the filtered view open/preview index into
	// CoverArt set, cache empty: metadata must appear immediately. The
	// background fetch fails (the fake library has no URL), so the preview
	// stays text-only — the UI never blocks on the network.
	av.previewChanged(0, "", "", 0)

	got := a.statusBar.GetText(false)
	if !strings.Contains(got, "John Coltrane") || !strings.Contains(got, "Blue Train") {
		t.Fatalf("metadata not shown immediately: %q", got)
	}
	if strings.Contains(got, brailleMarker) {
		t.Fatalf("preview blocked on network: %q", got)
	}
}

func TestAlbumViewStalePreviewDropped(t *testing.T) {
	a := newHomepageTestApp()
	a.library = &albumTestLibrary{albums: albumFixtures}
	av := a.albumView
	av.isActive = true

	av.albums = albumFixtures
	av.loaded = true
	av.render() // populate shown, the filtered view open/preview index into
	av.previewChanged(0, "", "", 0)
	textAfterTrigger := a.statusBar.GetText(false)

	// A newer highlight (or a Close) supersedes the fetch in flight.
	av.previewSeq++
	av.finishPreview(av.previewSeq-1, albumFixtures[0], a.coverCols())

	if got := a.statusBar.GetText(false); got != textAfterTrigger {
		t.Fatalf("stale preview overwrote the panel: %q", got)
	}
}

func TestAlbumCoverCacheBounded(t *testing.T) {
	av := &AlbumView{}
	for i := 0; i < coverCacheMax+1; i++ {
		av.storeCover(fmt.Sprintf("cv%d", i), 12, "cover")
		av.previewMu.RLock()
		n := len(av.coverCache)
		av.previewMu.RUnlock()
		if n > coverCacheMax {
			t.Fatalf("cache exceeded cap at %d entries", n)
		}
	}
	// After the wholesale drop, storing and reading still work.
	av.storeCover("late", 12, "cover")
	if got := av.cachedCover("late", 12); got != "cover" {
		t.Fatalf("lookup after reset failed: %q", got)
	}
}

func TestAlbumTracksBackToLibrary(t *testing.T) {
	a := newHomepageTestApp()
	a.installLibrary([]domain.Song{{ID: "l1", Title: "Lib"}})
	a.applyAlbum(&albumFixtures[0], albumSongs)

	if a.currentKind() != listAlbum {
		t.Fatal("album tracks not on screen")
	}

	capture := a.tviewApp.GetInputCapture()
	if capture(tcell.NewEventKey(tcell.KeyEsc, 0, tcell.ModNone)) != nil {
		t.Fatal("ESC should be consumed")
	}
	if a.currentKind() != listLibrary {
		t.Fatal("ESC did not return to the library")
	}
	if a.album != nil {
		t.Fatal("album state not cleared")
	}
}

func TestTabStripThreeTabs(t *testing.T) {
	a := newHomepageTestApp()

	libraryTab := "[" + tagAccent + "::b]Library[-:-:-]"
	albumsTab := "[" + tagAccent + "::b]Albums[-:-:-]"
	playlistsTab := "[" + tagAccent + "::b]Playlists[-:-:-]"

	// Library view: only Library active.
	strip := a.tabStrip()
	if !strings.Contains(strip, libraryTab) ||
		strings.Contains(strip, albumsTab) || strings.Contains(strip, playlistsTab) {
		t.Fatalf("library view strip wrong: %q", strip)
	}

	// Albums page showing: Albums active, Library not.
	a.albumView.Show()
	strip = a.tabStrip()
	if !strings.Contains(strip, albumsTab) || strings.Contains(strip, libraryTab) {
		t.Fatalf("albums page strip wrong: %q", strip)
	}
	a.albumView.Close()

	// Album tracks on screen: Albums active even off the page.
	a.applyAlbum(&albumFixtures[0], albumSongs)
	strip = a.tabStrip()
	if !strings.Contains(strip, albumsTab) || strings.Contains(strip, libraryTab) {
		t.Fatalf("album kind strip wrong: %q", strip)
	}

	// Playlist open: Playlists active, Albums not.
	a.applyPlaylist(&domain.Playlist{ID: "pl1", Name: "Mix"}, []domain.Song{{ID: "p1"}})
	strip = a.tabStrip()
	if !strings.Contains(strip, playlistsTab) || strings.Contains(strip, albumsTab) {
		t.Fatalf("playlist strip wrong: %q", strip)
	}
}
