package ui

import (
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/yhkl-dev/NaviCLI/domain"
)

// AlbumView is the Albums tab page, embedded in the right panel.
// Read-only: it lists the server's albums, previews the highlighted one in
// the left status panel, and opens one with Enter to play it in album order.
type AlbumView struct {
	app         *App
	list        *tview.List
	searchInput *tview.InputField
	hint        *tview.TextView
	isActive    bool
	albums      []domain.Album // full list, in server order
	filter      string         // lowercased search query (UI goroutine only)
	shown       []domain.Album // filtered rows on screen (UI goroutine only)
	loaded      bool
	loadSeq     uint64 // late list responses with an old seq are dropped
	openSeq     uint64 // late album-track responses with an old seq are dropped

	// Cover preview state. Always guarded by previewMu except the isActive
	// flag (UI goroutine only). The cache stores rendered panel text, not
	// images: a cache hit *is* the render memo, so there are no rendered*
	// fields, and no decoded image outlives the goroutine that produced it.
	previewMu  sync.RWMutex
	coverCache map[coverKey]string // rendered panel cover text
	previewSeq uint64              // current highlighted album; stale fetches are dropped
}

// coverKey identifies one cached cover rendering: the cover art ID plus the
// terminal cell width it was rendered at.
type coverKey struct {
	id   string
	cols int
}

// coverCacheMax bounds the preview cache at roughly 4.5 MB (512 × ~9 KB).
// Browsing benefits from recent entries; a full cache is dropped wholesale —
// the re-fetch cost is one request per album, and LRU bookkeeping buys
// nothing here.
const coverCacheMax = 512

func NewAlbumView(app *App) *AlbumView {
	av := &AlbumView{app: app}

	av.list = tview.NewList().
		ShowSecondaryText(true).
		SetHighlightFullLine(true).
		SetMainTextColor(colFg).
		SetSecondaryTextColor(colFgDim).
		SetSelectedTextColor(colFg).
		SetSelectedBackgroundColor(colSelection).
		SetSelectedFunc(av.openSelected).
		SetChangedFunc(av.previewChanged)

	// The album filter mirrors the songs-page search box: same styling, same
	// label, live filtering over the in-memory list.
	av.searchInput = tview.NewInputField().
		SetLabel("[" + tagFgFaint + "]/ ").
		SetFieldWidth(0).
		SetPlaceholder("filter albums").
		SetPlaceholderStyle(tcell.StyleDefault.
			Background(tcell.ColorDefault).
			Foreground(colFgFaint)).
		SetFieldBackgroundColor(tcell.ColorDefault)
	av.searchInput.SetBorder(false)
	av.searchInput.SetChangedFunc(av.applyFilter)
	av.searchInput.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			av.app.tviewApp.SetFocus(av.list)
		}
	})

	av.hint = tview.NewTextView().
		SetDynamicColors(true).
		SetText("[" + tagFgFaint + "]  Enter open · / filter · Tab playlists · ESC back[-]")

	return av
}

// Show switches to the albums page and (re)loads the album list.
func (av *AlbumView) Show() {
	av.isActive = true
	av.app.rightPages.SwitchToPage("albums")
	av.app.tviewApp.SetFocus(av.list)
	// SetText triggers SetChangedFunc, which applies the (now empty) filter:
	// a stale filter never survives a reopen.
	av.searchInput.SetText("")
	av.load()
	av.app.updateSortTitle()
}

// Close switches back to the songs page and restores the now-playing panel:
// the preview owns the status bar while this tab is open, so closing must
// put the real now-playing text back.
func (av *AlbumView) Close() {
	av.isActive = false
	av.previewSeq++ // drop in-flight preview fetches
	av.app.rightPages.SwitchToPage("songs")
	av.app.tviewApp.SetFocus(av.app.songTable)
	if av.app.statusBar != nil {
		av.app.statusBar.SetText(av.app.nowPlayingText())
	}
	av.app.updateSortTitle()
}

// IsActive reports whether the modal is on screen.
func (av *AlbumView) IsActive() bool { return av.isActive }

// HandleKey routes keys while the albums page is showing. ESC and 'a' return
// to the songs page; Tab, Backtab and L continue to Playlists; '/' focuses
// the search box (which only exists on the songs page); '?' opens help; j/k
// move the selection. Everything else falls through to the tview List, which
// handles arrows, PgUp/PgDn and Home/End natively. Tab must be intercepted
// here because tview.List also treats it as Down.
func (av *AlbumView) HandleKey(event *tcell.EventKey) *tcell.EventKey {
	// While the album filter box has focus it receives typing: ESC clears the
	// filter and returns to the list (it must not close the tab), Down/Tab
	// hand over to the list. Everything else passes through to the InputField.
	if av.app.tviewApp.GetFocus() == av.searchInput {
		switch event.Key() {
		case tcell.KeyEscape:
			av.clearFilter()
			av.app.tviewApp.SetFocus(av.list)
			return nil
		case tcell.KeyDown, tcell.KeyTab:
			av.app.tviewApp.SetFocus(av.list)
			return nil
		}
		return event
	}

	switch {
	case event.Key() == tcell.KeyEscape,
		event.Rune() == 'a':
		av.Close()
		return nil
	case event.Key() == tcell.KeyTab, event.Key() == tcell.KeyBacktab,
		event.Rune() == 'L':
		av.Close()
		av.app.playlistView.Show()
		return nil
	case event.Rune() == '/':
		av.app.tviewApp.SetFocus(av.searchInput)
		return nil
	case event.Rune() == '?':
		av.app.showHelp()
		return nil
	case event.Rune() == 'j':
		return tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
	case event.Rune() == 'k':
		return tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
	}
	return event
}

// load fetches the album list in the background. A late response from a
// previous open is dropped by loadSeq, same pattern as PlaylistView.load.
func (av *AlbumView) load() {
	if av.app.library == nil {
		// Tests and early startup have no library wired.
		av.clearItems()
		av.list.AddItem("No server", "", 0, nil)
		return
	}
	av.loadSeq++
	seq := av.loadSeq
	av.albums = nil
	av.loaded = false
	av.clearItems()
	av.list.AddItem("Loading...", "", 0, nil)

	go func() {
		albums, err := av.app.library.GetAlbums()
		av.app.tviewApp.QueueUpdateDraw(func() {
			av.finishLoad(seq, albums, err)
		})
	}()
}

// finishLoad installs a fetched album list on the UI goroutine and drops a
// response from a superseded open (loadSeq).
func (av *AlbumView) finishLoad(seq uint64, albums []domain.Album, err error) {
	if seq != av.loadSeq {
		return
	}
	if err != nil {
		av.clearItems()
		av.list.AddItem("Failed: "+err.Error(), "", 0, nil)
		return
	}
	av.albums = albums
	av.loaded = true
	av.render()
}

// render fills the list with the filtered album view: one row per album,
// "  Artist — Name" with the song count as secondary text. shown holds
// exactly what is on screen (the "No matches" row is not an album), so row
// indices stay valid for opening and previewing. No ▶ marker: albums are not
// "current"; the now-playing cover stays in the left panel.
func (av *AlbumView) render() {
	av.clearItems()
	av.shown = nil
	for _, al := range av.albums {
		if av.filter != "" &&
			!strings.Contains(strings.ToLower(al.Artist), av.filter) &&
			!strings.Contains(strings.ToLower(al.Name), av.filter) {
			continue
		}
		av.shown = append(av.shown, al)
		main := "  " + al.Artist + " — " + al.Name
		sub := fmt.Sprintf("%d songs", al.SongCount)
		av.list.AddItem(main, sub, 0, nil)
	}
	if len(av.shown) == 0 {
		av.list.AddItem("No matches", "", 0, nil)
	}
}

// applyFilter stores the lowercased query and re-renders. Filtering is live
// per keystroke: the album list is already in memory, so it costs no network.
func (av *AlbumView) applyFilter(text string) {
	av.filter = strings.ToLower(strings.TrimSpace(text))
	if av.loaded {
		av.render()
	}
}

// clearFilter empties the box; SetText triggers SetChangedFunc, which applies
// the (now empty) filter.
func (av *AlbumView) clearFilter() {
	av.searchInput.SetText("")
}

// openSelected opens the album under the cursor and closes the modal.
// The Loading.../Failed/No matches rows are not albums and do nothing.
func (av *AlbumView) openSelected(index int, _, _ string, _ rune) {
	if !av.loaded || index < 0 || index >= len(av.shown) {
		return
	}
	al := av.shown[index]
	av.Close()
	av.openAlbum(al)
}

// openAlbum fetches an album's tracks in the background and installs them on
// the UI goroutine. Playback then walks totalSongs like any list. openSeq
// drops the response of an open the user superseded before it arrived, same
// pattern as PlaylistView.openPlaylist.
func (av *AlbumView) openAlbum(al domain.Album) {
	av.openSeq++
	seq := av.openSeq
	a := av.app
	go func() {
		songs, err := a.library.GetAlbum(al.ID)
		if err != nil {
			log.Printf("open album %s: %v", al.Name, err)
		}
		a.tviewApp.QueueUpdateDraw(func() {
			av.finishOpenAlbum(seq, &al, songs, err)
		})
	}()
}

// finishOpenAlbum installs a fetched album on the UI goroutine and drops a
// response from a superseded open (openSeq).
func (av *AlbumView) finishOpenAlbum(seq uint64, al *domain.Album, songs []domain.Song, err error) {
	if seq != av.openSeq {
		return
	}
	if err != nil {
		if av.app.statusBar != nil {
			av.app.statusBar.SetText("[" + tagDanger + "]Failed to open album: " + err.Error())
		}
		return
	}
	av.app.applyAlbum(al, songs)
}

// applyAlbum installs a fetched album on the UI goroutine. It selects the
// Default sort mode so the album plays in its own order, exactly like
// applyPlaylist.
func (a *App) applyAlbum(al *domain.Album, songs []domain.Song) {
	a.isSearchMode = false
	a.searchSeq++ // drop in-flight search responses
	a.resetSearchInput()
	a.songsMu.Lock()
	a.sortMode = len(sortModes) - 1 // Default
	a.songsMu.Unlock()
	a.showList(songs, nil, al)
}

// showAlbums toggles the album modal (a key).
func (a *App) showAlbums() {
	if a.albumView == nil {
		return
	}
	if a.albumView.IsActive() {
		a.albumView.Close()
		return
	}
	a.albumView.Show()
}

// clearItems empties the list; tview's List has no ClearEntries.
func (av *AlbumView) clearItems() {
	for i := av.list.GetItemCount() - 1; i >= 0; i-- {
		av.list.RemoveItem(i)
	}
}

// previewChanged is the list's SetChangedFunc: it previews the highlighted
// album in the left status panel.
//
// Status bar ownership: while the Albums tab is active, the preview owns the
// status bar; the song-change paths may overwrite it at any time (now playing
// always wins), and the preview is then re-shown on the next highlight
// change. Close always restores now playing.
//
// The cover cache stores rendered text keyed by (coverArt, cols): a cache hit
// needs no network, no decode, and no re-render. A terminal resize changes
// cols, so entries miss and covers re-fetch on the next highlight move —
// accepted: resize is rare, and surviving it would mean caching decoded
// images, the exact cost this design avoids.
func (av *AlbumView) previewChanged(index int, _, _ string, _ rune) {
	if !av.loaded || index < 0 || index >= len(av.shown) {
		return
	}
	al := av.shown[index]
	av.previewSeq++
	seq := av.previewSeq

	cols := av.app.coverCols()
	cover := av.cachedCover(al.CoverArt, cols)
	if av.app.statusBar != nil {
		av.app.statusBar.SetText(av.albumPreviewText(al, cover))
	}
	if al.CoverArt == "" || cover != "" {
		return
	}

	a := av.app
	go func() {
		// Cover is decorative: a failed fetch leaves the text-only preview
		// up, silently.
		img, err := fetchCover(a.library.GetCoverArtURL(al.CoverArt))
		if err != nil || img == nil {
			return
		}
		av.storeCover(al.CoverArt, cols, renderCoverImage(img, cols))
		a.tviewApp.QueueUpdateDraw(func() {
			av.finishPreview(seq, al, cols)
		})
	}()
}

// finishPreview re-shows the preview after a cover fetch completed. It runs
// on the UI goroutine and drops stale fetches (previewSeq) as well as
// fetches from a tab the user already closed.
func (av *AlbumView) finishPreview(seq uint64, al domain.Album, cols int) {
	if seq != av.previewSeq || !av.isActive {
		return
	}
	if av.app.statusBar != nil {
		av.app.statusBar.SetText(av.albumPreviewText(al, av.cachedCover(al.CoverArt, cols)))
	}
}

// albumPreviewText builds the left-panel preview: the cached cover rendering
// (when available), then artist and name. The name is bold, mirroring the
// now-playing panel's title styling; an empty artist skips its line.
func (av *AlbumView) albumPreviewText(al domain.Album, cover string) string {
	coverSection := ""
	if cover != "" {
		coverSection = cover + "\n"
	}
	meta := ""
	if al.Artist != "" {
		meta += "  [" + tagFgDim + "]" + al.Artist + "\n"
	}
	meta += "  [" + tagFg + "::b]" + al.Name + "[-:-:-]\n"
	return "\n" + coverSection + meta
}

// cachedCover returns the stored rendering for (coverArtID, cols), or "" when
// there is none (empty ID, no cache, or a miss after a resize).
func (av *AlbumView) cachedCover(id string, cols int) string {
	if id == "" {
		return ""
	}
	av.previewMu.RLock()
	defer av.previewMu.RUnlock()
	return av.coverCache[coverKey{id: id, cols: cols}]
}

// storeCover caches a rendered cover. A full cache is dropped wholesale:
// browsing benefits from recent entries, and eviction bookkeeping buys
// nothing here.
func (av *AlbumView) storeCover(id string, cols int, text string) {
	if id == "" || text == "" {
		return
	}
	av.previewMu.Lock()
	defer av.previewMu.Unlock()
	if av.coverCache == nil {
		av.coverCache = make(map[coverKey]string)
	}
	if len(av.coverCache) >= coverCacheMax {
		av.coverCache = make(map[coverKey]string)
	}
	av.coverCache[coverKey{id: id, cols: cols}] = text
}
