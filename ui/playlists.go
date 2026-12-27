package ui

import (
	"fmt"
	"log"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/yhkl-dev/NaviCLI/domain"
)

// PlaylistView is the Playlists tab page, embedded in the right panel.
// Read-only: it lists the server's playlists and opens one with Enter to
// play it in its own order.
type PlaylistView struct {
	app       *App
	list      *tview.List
	hint      *tview.TextView
	isActive  bool
	playlists []domain.Playlist
	loaded    bool
	loadSeq   uint64 // increments per load; late responses with an old seq are dropped
	openSeq   uint64 // increments per open; a response from a superseded open is dropped
}

func NewPlaylistView(app *App) *PlaylistView {
	pv := &PlaylistView{app: app}

	pv.list = tview.NewList().
		ShowSecondaryText(true).
		SetHighlightFullLine(true).
		SetMainTextColor(colFg).
		SetSecondaryTextColor(colFgDim).
		SetSelectedTextColor(colFg).
		SetSelectedBackgroundColor(colSelection).
		SetSelectedFunc(pv.openSelected)

	pv.hint = tview.NewTextView().
		SetDynamicColors(true).
		SetText("[" + tagFgFaint + "]  Enter open · Tab library · ESC back[-]")

	return pv
}

// Show switches to the playlists page and (re)loads the playlist list.
func (pv *PlaylistView) Show() {
	pv.isActive = true
	pv.app.rightPages.SwitchToPage("playlists")
	pv.app.tviewApp.SetFocus(pv.list)
	pv.load()
	pv.app.updateSortTitle()
}

// Close switches back to the songs page.
func (pv *PlaylistView) Close() {
	pv.isActive = false
	pv.app.rightPages.SwitchToPage("songs")
	pv.app.tviewApp.SetFocus(pv.app.songTable)
	pv.app.updateSortTitle()
}

// IsActive reports whether the modal is on screen.
func (pv *PlaylistView) IsActive() bool { return pv.isActive }

// HandleKey routes keys while the playlists page is showing. ESC, Tab and L
// return to the songs page; '/' focuses the search box (which only exists on
// that page); '?' opens help; j/k move the selection. Everything else falls
// through to the tview List, which handles arrows, PgUp/PgDn and Home/End
// natively. Tab must be intercepted here because tview.List also treats it
// as Down.
func (pv *PlaylistView) HandleKey(event *tcell.EventKey) *tcell.EventKey {
	switch {
	case event.Key() == tcell.KeyEscape,
		event.Key() == tcell.KeyTab, event.Key() == tcell.KeyBacktab,
		event.Rune() == 'L':
		pv.Close()
		return nil
	case event.Rune() == '/':
		// The search box only exists on the songs page: switch first.
		pv.Close()
		pv.app.tviewApp.SetFocus(pv.app.searchInput)
		return nil
	case event.Rune() == '?':
		pv.app.showHelp()
		return nil
	case event.Rune() == 'a':
		// While the playlists page is active, 'a' jumps directly to Albums.
		// Without this, 'a' is swallowed by the modal capture and does
		// nothing, which feels broken next to Tab.
		pv.Close()
		if pv.app.albumView != nil {
			pv.app.albumView.Show()
		}
		return nil
	case event.Rune() == 'j':
		return tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
	case event.Rune() == 'k':
		return tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
	}
	return event
}

// load fetches the playlist list in the background. A late response from a
// previous open is dropped by loadSeq, same pattern as searchSeq.
func (pv *PlaylistView) load() {
	if pv.app.library == nil {
		// Tests and early startup have no library wired.
		pv.clearItems()
		pv.list.AddItem("No server", "", 0, nil)
		return
	}
	pv.loadSeq++
	seq := pv.loadSeq
	pv.playlists = nil
	pv.loaded = false
	pv.clearItems()
	pv.list.AddItem("Loading...", "", 0, nil)

	go func() {
		playlists, err := pv.app.library.GetPlaylists()
		pv.app.tviewApp.QueueUpdateDraw(func() {
			if seq != pv.loadSeq {
				return
			}
			if err != nil {
				pv.clearItems()
				pv.list.AddItem("Failed: "+err.Error(), "", 0, nil)
				return
			}
			pv.playlists = playlists
			pv.loaded = true
			pv.render()
		})
	}()
}

// render fills the list. The playlist currently on screen is marked with a
// ▶; entries owned by someone else show their owner.
func (pv *PlaylistView) render() {
	pv.clearItems()
	for _, p := range pv.playlists {
		main := "  " + p.Name
		if pv.app.playlist != nil && pv.app.playlist.ID == p.ID {
			main = "▶ " + p.Name
		}
		sub := fmt.Sprintf("%d songs · %s", p.SongCount, FormatDuration(p.Duration))
		if p.Owner != "" && p.Owner != pv.app.cfg.Server.Username {
			sub += " · " + p.Owner
		}
		pv.list.AddItem(main, sub, 0, nil)
	}
}

// openSelected opens the playlist under the cursor and closes the modal.
// The Loading.../Failed rows are not playlists and do nothing.
func (pv *PlaylistView) openSelected(index int, _, _ string, _ rune) {
	if !pv.loaded || index >= len(pv.playlists) {
		return
	}
	p := pv.playlists[index]
	pv.Close()
	pv.openPlaylist(p)
}

// clearItems empties the list; tview's List has no ClearEntries.
func (pv *PlaylistView) clearItems() {
	for i := pv.list.GetItemCount() - 1; i >= 0; i-- {
		pv.list.RemoveItem(i)
	}
}

// showPlaylists toggles the playlist modal (L key).
func (a *App) showPlaylists() {
	if a.playlistView == nil {
		return
	}
	if a.playlistView.IsActive() {
		a.playlistView.Close()
		return
	}
	a.playlistView.Show()
}

// openPlaylist fetches a playlist's tracks in the background and installs
// them on the UI goroutine. Playback then walks totalSongs like any list.
// openSeq drops the response of an open the user superseded before it
// arrived, same pattern as searchSeq and loadSeq.
func (pv *PlaylistView) openPlaylist(p domain.Playlist) {
	pv.openSeq++
	seq := pv.openSeq
	a := pv.app
	go func() {
		songs, err := a.library.GetPlaylist(p.ID)
		if err != nil {
			log.Printf("open playlist %s: %v", p.Name, err)
			a.tviewApp.QueueUpdateDraw(func() {
				if seq != pv.openSeq {
					return
				}
				if a.statusBar != nil {
					a.statusBar.SetText("[" + tagDanger + "]Failed to open playlist: " + err.Error())
				}
			})
			return
		}
		a.tviewApp.QueueUpdateDraw(func() {
			if seq != pv.openSeq {
				return
			}
			a.applyPlaylist(&p, songs)
		})
	}()
}

// applyPlaylist installs a fetched playlist on the UI goroutine. It selects
// the Default sort mode so the playlist plays in its own order; shuffling
// with s and cycling back to Default restores it.
func (a *App) applyPlaylist(pl *domain.Playlist, songs []domain.Song) {
	a.isSearchMode = false
	a.searchSeq++ // drop in-flight search responses
	a.resetSearchInput()
	a.songsMu.Lock()
	a.sortMode = len(sortModes) - 1 // Default
	a.songsMu.Unlock()
	a.showList(songs, pl, nil)
}
