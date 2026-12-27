package ui

import (
	"math/rand"
	"sort"

	"github.com/yhkl-dev/NaviCLI/domain"
)

// The list model: one set of fields describes every list NaviCLI can show —
// the library, search results, or a playlist — so paging, sorting, and
// playback share a single path no matter which list is on screen.
//
//	librarySongs  the whole library, sole owner; written only by installLibrary
//	sourceSongs   the list on screen now, unsorted
//	totalSongs    sourceSongs sorted under the current mode; playback walks it
//
// All three live under songsMu. isSearchMode/playlist are UI-goroutine-only
// state (the tview event loop) and need no lock.

// listKind says which list is on screen. It is derived from the same state
// the title bar and ESC routing read, never stored, so the two cannot drift.
type listKind int

const (
	listLibrary  listKind = iota // sourceSongs == librarySongs
	listSearch                   // sourceSongs == search results
	listPlaylist                 // sourceSongs == one playlist's tracks; playlist non-nil
	listAlbum                    // sourceSongs == one album's tracks; album non-nil
)

// currentKind reports which list is displayed. UI goroutine only.
func (a *App) currentKind() listKind {
	if a.album != nil {
		return listAlbum
	}
	if a.playlist != nil {
		return listPlaylist
	}
	if a.isSearchMode {
		return listSearch
	}
	return listLibrary
}

// tabLabel renders one title-bar tab: accent bold when active, faint
// otherwise.
func tabLabel(label string, active bool) string {
	if active {
		return "[" + tagAccent + "::b]" + label + "[-:-:-]"
	}
	return "[" + tagFgFaint + "]" + label + "[-:-:-]"
}

// tabStrip is the right title bar's tab row. A tab is active while its page
// is showing or while its kind of list is on screen. UI goroutine only.
func (a *App) tabStrip() string {
	albumsActive := (a.albumView != nil && a.albumView.IsActive()) || a.currentKind() == listAlbum
	playlistsActive := (a.playlistView != nil && a.playlistView.IsActive()) || a.currentKind() == listPlaylist
	libActive := !albumsActive && !playlistsActive
	return tabLabel("Library", libActive) + "  " +
		tabLabel("Albums", albumsActive) + "  " +
		tabLabel("Playlists", playlistsActive)
}

// contextLabel names what the Library tab is showing: nothing, a search,
// the open playlist, or the open album (name truncated to 16 runes so the
// page info fits in 80 columns). UI goroutine only.
func (a *App) contextLabel() string {
	switch a.currentKind() {
	case listSearch:
		return "  [" + tagFgDim + "]› Search[-:-:-]"
	case listPlaylist:
		r := []rune(a.playlist.Name)
		if len(r) > 16 {
			r = append(r[:16:16], '…')
		}
		return "  [" + tagFgDim + "]› " + string(r) + "[-:-:-]"
	case listAlbum:
		r := []rune(a.album.Name)
		if len(r) > 16 {
			r = append(r[:16:16], '…')
		}
		return "  [" + tagFgDim + "]› " + string(r) + "[-:-:-]"
	}
	return ""
}

// sortModes maps a sort index to a function that reorders a private copy of
// sourceSongs in place. The source list itself is never mutated, so cycling
// back to Default always restores the original order.
var sortModes = []struct {
	name  string
	apply func(s []domain.Song)
}{
	{"Random", shuffleSongs},
	{"Title", by(func(a, b domain.Song) bool { return a.Title < b.Title })},
	{"Artist", by(func(a, b domain.Song) bool { return a.Artist < b.Artist })},
	{"Album", by(func(a, b domain.Song) bool {
		if a.Album != b.Album {
			return a.Album < b.Album
		}
		return a.Track < b.Track
	})},
	{"Default", func([]domain.Song) {}},
}

func shuffleSongs(s []domain.Song) {
	rand.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
}

// by wraps a comparison into a stable in-place sort.
func by(less func(a, b domain.Song) bool) func([]domain.Song) {
	return func(s []domain.Song) {
		sort.SliceStable(s, func(i, j int) bool { return less(s[i], s[j]) })
	}
}

// SortSongs rebuilds totalSongs (the playback view) from sourceSongs under
// the current sort mode. Every mode reorders a private copy, so the source
// list is never mutated and Default restores the original order.
func (a *App) SortSongs() {
	a.songsMu.Lock()
	defer a.songsMu.Unlock()
	mode := sortModes[a.sortMode]
	sorted := make([]domain.Song, len(a.sourceSongs))
	copy(sorted, a.sourceSongs)
	mode.apply(sorted)
	a.totalSongs = sorted
}

func (a *App) cycleSortMode() {
	a.songsMu.Lock()
	a.sortMode = (a.sortMode + 1) % len(sortModes)
	a.songsMu.Unlock()
	a.refreshList()
}

// setSongs records a freshly fetched library on the UI goroutine.
func (a *App) setSongs(songs []domain.Song) {
	a.tviewApp.QueueUpdateDraw(func() {
		a.installLibrary(songs)
	})
}

// installLibrary records a library refresh (UI goroutine only). A search or
// playlist on screen stays put: the new library is picked up when that list
// closes, so no pending-refresh snapshot is needed.
func (a *App) installLibrary(songs []domain.Song) {
	a.songsMu.Lock()
	a.librarySongs = songs
	a.songsMu.Unlock()
	if a.currentKind() != listLibrary {
		return
	}
	a.showList(songs, nil, nil)
}

// showList swaps the list on screen: back to page 1, sort, redraw.
// pl and al are mutually exclusive: the list is a playlist, an album, or
// neither (library/search) — never both. UI goroutine only.
func (a *App) showList(src []domain.Song, pl *domain.Playlist, al *domain.Album) {
	a.playlist = pl
	a.album = al
	a.songsMu.Lock()
	a.sourceSongs = src
	a.totalPages = (len(src) + a.pageSize - 1) / a.pageSize
	if a.totalPages == 0 {
		a.totalPages = 1
	}
	a.currentPage = 1
	a.songsMu.Unlock()
	a.refreshList()
}

// refreshList re-sorts and redraws without moving the page (cycleSortMode).
func (a *App) refreshList() {
	a.SortSongs()
	a.renderSongTable()
	a.updateStatusWithPageInfo()
}

// returnToLibrary puts the full library back on screen, ending any search or
// playlist view. It bumps searchSeq so in-flight search responses are
// dropped. UI goroutine only.
func (a *App) returnToLibrary() {
	a.isSearchMode = false
	a.searchSeq++
	a.songsMu.RLock()
	lib := a.librarySongs
	a.songsMu.RUnlock()
	a.showList(lib, nil, nil)
}
