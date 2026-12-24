package ui

import (
	"fmt"
	"log"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/yhkl-dev/NaviCLI/domain"
)

// PlaylistView is the modal playlist browser opened with L. Read-only: it
// lists the server's playlists and opens one with Enter to play it in its
// own order. Modeled on HelpView.
type PlaylistView struct {
	app       *App
	container *tview.Flex
	list      *tview.List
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

	pv.container = tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(pv.list, 0, 1, true)
	pv.container.SetBorder(true).
		SetTitle(" Playlists (Enter to open, ESC to close) ").
		SetBorderColor(colFgDim).
		SetTitleColor(colAccent)

	return pv
}

// Show opens the modal and (re)loads the playlist list.
func (pv *PlaylistView) Show() {
	pv.isActive = true
	modal := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().
			SetDirection(tview.FlexColumn).
			AddItem(nil, 0, 1, false).
			AddItem(pv.container, 70, 0, true).
			AddItem(nil, 0, 1, false), 20, 0, true).
		AddItem(nil, 0, 1, false)
	pv.app.tviewApp.SetRoot(modal, true)
	pv.app.tviewApp.SetFocus(pv.list)
	pv.load()
}

// Close returns to the main layout.
func (pv *PlaylistView) Close() {
	pv.isActive = false
	pv.app.tviewApp.SetRoot(pv.app.rootFlex, true)
	pv.app.tviewApp.SetFocus(pv.app.songTable)
}

// IsActive reports whether the modal is on screen.
func (pv *PlaylistView) IsActive() bool { return pv.isActive }

// HandleKey routes keys while the modal is open. ESC and L close it; j/k
// move the selection; everything else falls through to the tview List, which
// handles arrows, PgUp/PgDn and Home/End natively.
func (pv *PlaylistView) HandleKey(event *tcell.EventKey) *tcell.EventKey {
	switch {
	case event.Key() == tcell.KeyEscape || event.Rune() == 'L':
		pv.Close()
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
	a.showList(songs, pl)
}