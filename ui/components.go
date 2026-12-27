package ui

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/yhkl-dev/NaviCLI/domain"
)

func (a *App) createHomepage() {
	a.progressBar = tview.NewTextView().
		SetDynamicColors(true)
	a.progressBar.SetBorder(false)

	a.statusBar = tview.NewTextView().
		SetDynamicColors(true).
		SetScrollable(false).
		SetWrap(true)
	a.statusBar.SetBorder(false)

	// The placeholder paints its whole row when the field is empty. tview's
	// default placeholder style is a blue band that breaks the calm palette,
	// and SetFieldBackgroundColor only covers typed text, so override the
	// placeholder style itself: canvas background, faint hint color.
	a.searchInput = tview.NewInputField().
		SetLabel("[" + tagFgFaint + "]/ ").
		SetFieldWidth(0).
		SetPlaceholder("search").
		SetPlaceholderStyle(tcell.StyleDefault.
			Background(tcell.ColorDefault).
			Foreground(colFgFaint)).
		SetFieldBackgroundColor(tcell.ColorDefault)
	a.searchInput.SetBorder(false)

	a.songTable = tview.NewTable().
		SetBorders(false).
		SetSelectable(true, false).
		SetFixed(0, 0)
	a.songTable.SetBorder(false)

	a.helpView = NewHelpView(a)
	a.playlistView = NewPlaylistView(a)
	a.albumView = NewAlbumView(a)

	a.setupSearchInput()
	a.setupInputHandlers()

	a.leftTitleBar = tview.NewTextView().
		SetDynamicColors(true).
		SetText("[" + tagFg + "]Now playing")

	leftPanel := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(a.leftTitleBar, 1, 0, false).
		AddItem(a.statusBar, 0, 1, false)

	a.rightTitleBar = tview.NewTextView().
		SetDynamicColors(true).
		SetText("[" + tagFg + "]Library")

	// The right panel is three tab pages: the song list (search box on top),
	// the album browser, and the playlist browser. The title bar above them
	// carries the tabs.
	a.rightPages = tview.NewPages()
	a.rightPages.AddPage("songs", tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(nil, 1, 0, false).
		AddItem(a.searchInput, 1, 0, false).
		AddItem(nil, 1, 0, false).
		AddItem(a.songTable, 0, 1, true), true, true)
	a.rightPages.AddPage("albums", tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(nil, 1, 0, false).
		AddItem(a.albumView.searchInput, 1, 0, false).
		AddItem(nil, 1, 0, false).
		AddItem(a.albumView.list, 0, 1, true).
		AddItem(a.albumView.hint, 1, 0, false), true, false)
	a.rightPages.AddPage("playlists", tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(nil, 1, 0, false).
		AddItem(a.playlistView.list, 0, 1, true).
		AddItem(a.playlistView.hint, 1, 0, false), true, false)

	rightPanel := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(a.rightTitleBar, 1, 0, false).
		AddItem(a.rightPages, 0, 1, true)

	mainLayout := tview.NewFlex().
		SetDirection(tview.FlexColumn).
		AddItem(leftPanel, 0, 1, false).
		AddItem(rightPanel, 0, 3, true)

	a.rootFlex = tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(mainLayout, 0, 1, true).
		AddItem(a.progressBar, 3, 0, false)

	a.tviewApp.SetRoot(a.rootFlex, true)

	// Render the title bars with sort mode + connection dot. Without this the
	// headers stay bare until the first sort cycle or connection change.
	a.updateSortTitle()
}

func (a *App) setupSearchInput() {
	a.searchInput.SetChangedFunc(func(text string) {
		if text == "" && a.isSearchMode {
			a.clearSearch()
		}
	})

	a.searchInput.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			query := a.searchInput.GetText()
			if query != "" {
				a.performSearch(query)
			}
		} else if key == tcell.KeyEscape {
			a.clearSearch()
			a.tviewApp.SetFocus(a.songTable)
		}
	})

	a.searchInput.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			a.clearSearch()
			a.tviewApp.SetFocus(a.songTable)
			return nil
		}
		if event.Key() == tcell.KeyDown || event.Key() == tcell.KeyTab {
			a.tviewApp.SetFocus(a.songTable)
			return nil
		}
		return event
	})
}

// resetSearchInput empties the search box and its highlight. Called when a
// search is cleared and when a playlist takes the screen, so no stale query
// text lingers under the new list.
func (a *App) resetSearchInput() {
	a.searchInput.SetText("")
	a.searchInput.SetFieldBackgroundColor(tcell.ColorDefault)
}

func (a *App) setupInputHandlers() {
	a.songTable.SetSelectedFunc(func(row, column int) {
		if row >= 0 {
			_, _, _, loading := a.state.GetState()
			if loading {
				return
			}
			page, _ := a.pageInfo()
			a.songsMu.RLock()
			n := len(a.totalSongs)
			a.songsMu.RUnlock()
			globalIndex := (page-1)*a.pageSize + row/2
			if globalIndex < n {
				go a.playSongAtIndex(globalIndex)
			}
		}
	})

	a.setupKeyBindings()
	a.setupGlobalInputHandler()
}

func (a *App) setupKeyBindings() {
	km := a.keyBindings

	km.RegisterKeyBinding(
		KeyAction{name: "togglePlayPause", handler: a.handleSpaceKey},
		[]tcell.Key{},
		[]rune{' '},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "nextSong", handler: a.playNextSong},
		[]tcell.Key{tcell.KeyRight},
		[]rune{'n', 'N', 'l'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "prevSong", handler: a.playPreviousSong},
		[]tcell.Key{tcell.KeyLeft},
		[]rune{'p', 'P', 'h'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "nextPage", handler: a.nextPage},
		[]tcell.Key{tcell.KeyPgDn},
		[]rune{']', '>', 'J'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "prevPage", handler: a.previousPage},
		[]tcell.Key{tcell.KeyPgUp},
		[]rune{'[', '<', 'K'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "moveRowDown", handler: a.moveRowDown},
		[]tcell.Key{tcell.KeyDown},
		[]rune{'j'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "moveRowUp", handler: a.moveRowUp},
		[]tcell.Key{tcell.KeyUp},
		[]rune{'k'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "goStart", handler: a.goToFirstPage},
		[]tcell.Key{},
		[]rune{'G'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "goEnd", handler: a.goToLastPage},
		[]tcell.Key{},
		[]rune{'G'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "volumeUp", handler: a.volumeUp},
		[]tcell.Key{},
		[]rune{'+', '='},
	)
	km.RegisterKeyBinding(
		KeyAction{name: "volumeDown", handler: a.volumeDown},
		[]tcell.Key{},
		[]rune{'-', '_'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "seekBack", handler: a.seekBackward},
		[]tcell.Key{},
		[]rune{','},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "seekForward", handler: a.seekForward},
		[]tcell.Key{},
		[]rune{'.'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "search", handler: func() {
			a.tviewApp.SetFocus(a.searchInput)
		}},
		[]tcell.Key{},
		[]rune{'/'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "help", handler: a.showHelp},
		[]tcell.Key{},
		[]rune{'?'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "playlists", handler: a.showPlaylists},
		[]tcell.Key{},
		[]rune{'L'},
	)

	// Tab/Backtab advance the three-tab strip (Library → Albums → Playlists →
	// Library). The global handler only reaches this from the songs page — the
	// album and playlist modals intercept Tab in their own HandleKey — so from
	// here the next stop is Albums.
	km.RegisterKeyBinding(
		KeyAction{name: "albums", handler: a.showAlbums},
		[]tcell.Key{tcell.KeyTab, tcell.KeyBacktab},
		[]rune{'a'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "sort", handler: a.cycleSortMode},
		[]tcell.Key{},
		[]rune{'s'},
	)

	km.RegisterKeyBinding(
		KeyAction{name: "repeat", handler: a.cycleRepeat},
		[]tcell.Key{},
		[]rune{'r'},
	)
}

func (a *App) setupGlobalInputHandler() {
	a.tviewApp.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if a.helpView != nil && a.helpView.IsActive() {
			if event.Key() == tcell.KeyEscape || event.Rune() == '?' {
				a.helpView.Close()
				return nil
			}
			return event
		}

		// While the playlist modal is open it gets every key: the global
		// j/k/s/L bindings below must not leak into it.
		if a.playlistView != nil && a.playlistView.IsActive() {
			return a.playlistView.HandleKey(event)
		}

		// The album modal gets every key the same way (they are never both
		// active; the playlist guard above is checked first).
		if a.albumView != nil && a.albumView.IsActive() {
			return a.albumView.HandleKey(event)
		}

		// The search box must receive typing: the global bindings below would
		// otherwise consume every bound rune (L, n, s, ...) before InputField
		// sees it. ESC / Down / Tab are handled by searchInput's own
		// InputCapture; Ctrl+C falls through to tview, which stops the app.
		if a.tviewApp.GetFocus() == a.searchInput {
			return event
		}

		if a.keyBindings.HandleKey(event) {
			return nil
		}

		switch event.Key() {
		case tcell.KeyEsc:
			switch a.currentKind() {
			case listSearch, listPlaylist, listAlbum:
				a.returnToLibrary()
			default:
				a.handleExit()
			}
			return nil
		case tcell.KeyCtrlC:
			a.handleExit()
			return nil
		}

		return event
	})
}

func (a *App) handleSpaceKey() {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("handleSpaceKey panic: %v", r)
			}
		}()

		currentSong, _, _, _ := a.state.GetState()
		if currentSong == nil {
			return
		}

		err := a.player.Pause()
		if err != nil {
			return
		}

		isPaused, err := a.player.IsPaused()
		if err != nil {
			return
		}

		newPlayingState := !isPaused
		a.state.SetPlaying(newPlayingState)

		if newPlayingState {
			a.updatePlayingDisplay(currentSong)
		} else {
			a.updatePausedDisplay(currentSong)
		}
	}()
}

func (a *App) handleExit() {
	if a.player != nil {
		a.player.Cleanup()
	}

	a.tviewApp.Stop()

	go func() {
		time.Sleep(1 * time.Second)
		os.Exit(0)
	}()
}

func (a *App) performSearch(query string) {
	a.isSearchMode = true
	a.searchSeq++
	req := a.searchSeq

	go func() {
		songs, err := a.library.SearchSongs(query, 100)
		if err != nil {
			a.tviewApp.QueueUpdateDraw(func() {
				if !a.isSearchMode || a.searchSeq != req {
					return
				}
				a.statusBar.SetText(fmt.Sprintf("["+tagDanger+"]Search failed: %v", err))
			})
			return
		}

		a.tviewApp.QueueUpdateDraw(func() {
			a.applySearchResult(req, songs)
		})
	}()
}

// applySearchResult installs search results on the UI goroutine, ignoring a
// response that was superseded by a clear or a newer search.
func (a *App) applySearchResult(req uint64, songs []domain.Song) {
	if !a.isSearchMode || a.searchSeq != req {
		return
	}
	a.showList(songs, nil, nil)
	a.searchInput.SetFieldBackgroundColor(tcell.ColorDefault)
	a.focusMainList()
}

// focusMainList hands focus to the list the right panel is showing: the
// playlists and albums pages hide the song table, so focusing it
// unconditionally would leave j/k and Enter driving an invisible list.
func (a *App) focusMainList() {
	if a.playlistView != nil && a.playlistView.IsActive() {
		a.tviewApp.SetFocus(a.playlistView.list)
		return
	}
	if a.albumView != nil && a.albumView.IsActive() {
		a.tviewApp.SetFocus(a.albumView.list)
		return
	}
	a.tviewApp.SetFocus(a.songTable)
}

func (a *App) clearSearch() {
	if a.isSearchMode {
		a.returnToLibrary()
	}
	a.resetSearchInput()
}

func (a *App) renderSongTable() {
	for i := a.songTable.GetRowCount() - 1; i >= 0; i-- {
		a.songTable.RemoveRow(i)
	}
	termWidth := a.getTerminalWidth()
	pageData := a.getCurrentPageData()

	currentSong, _, isPlaying, _ := a.state.GetState()

	// Cap the title/artist column so a long title cannot push the Time column
	// off-screen. The table fills ~3/4 of the terminal; reserve the indicator
	// (1) and Time (6) columns plus padding.
	titleMax := termWidth*3/4 - 8
	if titleMax < 10 {
		titleMax = 10
	}

	for i, song := range pageData {
		titleRow := 2 * i
		metaRow := 2*i + 1
		isCurrentTrack := isPlaying && currentSong != nil && currentSong.ID == song.ID

		rowStyle := tcell.StyleDefault.Foreground(colFg).Background(tcell.ColorDefault)
		indicator := " "
		indicatorColor := colFgDim
		titleColor := colFg
		if isCurrentTrack {
			indicator = "▶"
			indicatorColor = colAccent
			titleColor = colAccent
		}

		// Title row: marker, title, time.
		a.songTable.SetCell(titleRow, 0, tview.NewTableCell(indicator).
			SetStyle(rowStyle.Foreground(indicatorColor)))
		a.songTable.SetCell(titleRow, 1, tview.NewTableCell(song.Title).
			SetStyle(rowStyle.Foreground(titleColor).Attributes(tcell.AttrBold)).
			SetExpansion(1).
			SetMaxWidth(titleMax))
		if termWidth >= 40 {
			durColor := colFgDim
			if isCurrentTrack {
				durColor = colAccent
			}
			a.songTable.SetCell(titleRow, 2, tview.NewTableCell(FormatDuration(song.Duration)).
				SetStyle(rowStyle.Foreground(durColor)).
				SetAlign(tview.AlignRight))
		}

		// Meta row: artist · album, faint and indented under the title.
		meta := song.Artist
		if song.Album != "" {
			if meta != "" {
				meta += "  ·  "
			}
			meta += song.Album
		}
		a.songTable.SetCell(metaRow, 0, tview.NewTableCell(" ").SetStyle(rowStyle))
		a.songTable.SetCell(metaRow, 1, tview.NewTableCell("  "+meta).
			SetStyle(rowStyle.Foreground(colFgFaint)).
			SetExpansion(1).
			SetMaxWidth(titleMax))
	}

	a.songTable.SetSelectedStyle(tcell.StyleDefault.
		Background(colSelection).
		Foreground(colFg))

	a.songTable.ScrollToBeginning()
}

func (a *App) updateProgressBar() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if a.tviewApp == nil {
				return
			}

			a.tickCount.Add(1)

			currentSong, _, isPlaying, isLoading := a.state.GetState()
			if isLoading {
				a.idleStreak = 0
				a.playbackFailed = false
				continue
			}

			if !isPlaying {
				a.idleStreak = 0
				if a.playbackFailed {
					if currentSong != nil {
						a.updateBottomBar(0, "0:00", FormatDuration(currentSong.Duration), 0, "["+tagDanger+"]Playback failed", "◷")
					}
					continue
				}
				if currentSong != nil {
					a.updatePausedDisplay(currentSong)
				} else {
					a.updateIdleDisplay()
				}
				continue
			}

			a.playbackFailed = false

			if a.detectDeadPlayback() {
				// Stream died without an END_FILE event: stop pretending.
				a.state.SetPlaying(false)
				a.playbackFailed = true
				if currentSong != nil {
					a.updateBottomBar(0, "0:00", FormatDuration(currentSong.Duration), 0, "["+tagDanger+"]Playback failed", "◷")
				}
				continue
			}

			if a.playingUpdateMu.TryLock() {
				go func() {
					defer a.playingUpdateMu.Unlock()
					a.updatePlayingDisplay(currentSong)
				}()
			}

		case <-a.ctx.Done():
			return
		}
	}
}

func (a *App) updateIdleDisplay() {
	a.tviewApp.QueueUpdateDraw(func() {
		if a.progressBar != nil {
			a.progressBar.SetText(CreateIdleBottomBar())
		}
	})
}

func (a *App) updatePausedDisplay(song *domain.Song) {
	a.tviewApp.QueueUpdateDraw(func() {
		if a.progressBar != nil && a.statusBar != nil {
			currentPos, _, err := a.player.GetProgress()
			if err != nil || currentPos < 0 {
				currentPos = 0
			}

			totalDuration := float64(song.Duration)
			currentTime := FormatDuration(int(currentPos))
			totalTime := FormatDuration(song.Duration)

			progress := 0.0
			if totalDuration > 0 {
				progress = currentPos / totalDuration
			}
			if progress > 1 {
				progress = 1
			}

			volumeVal := 0.0
			if vol, err := a.player.GetVolume(); err == nil {
				volumeVal = vol
			}

			spinner := SpinnerChar(int(a.tickCount.Load()))
			bottomBar := CreateBottomBar(progress, a.cfg.UI.ProgressBarWidth, currentTime, totalTime, volumeVal,
				"["+tagWarn+"]⏸ PAUSED", spinner)
			a.progressBar.SetText(bottomBar)
			a.statusBar.SetText(a.nowPlaying(*song, CreateTrackExtras(*song)))
		}
	})
}

func (a *App) updatePlayingDisplay(song *domain.Song) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("updatePlayingDisplay panic: %v", r)
		}
	}()

	if song == nil {
		return
	}

	currentPos, _, err := a.player.GetProgress()
	if err != nil || currentPos < 0 {
		return
	}

	totalDuration := float64(song.Duration)
	if totalDuration <= 0 {
		return
	}

	currentTime := FormatDuration(int(currentPos))
	totalTime := FormatDuration(song.Duration)

	progress := currentPos / totalDuration
	if progress > 1 {
		progress = 1
	}

	volumeVal := 0.0
	if vol, err := a.player.GetVolume(); err == nil {
		volumeVal = vol
	}

	spinner := SpinnerChar(int(a.tickCount.Load()))
	bottomBar := CreateBottomBar(progress, a.cfg.UI.ProgressBarWidth, currentTime, totalTime, volumeVal,
		"["+tagAccent+"]▶ PLAYING", spinner)

	a.tviewApp.QueueUpdateDraw(func() {
		if a.progressBar != nil {
			a.progressBar.SetText(bottomBar)
		}
		if a.statusBar != nil {
			a.statusBar.SetText(a.nowPlaying(*song, CreateTrackExtras(*song)))
		}
	})
}

func (a *App) showHelp() {
	if a.helpView == nil {
		return
	}

	modal := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().
			SetDirection(tview.FlexColumn).
			AddItem(nil, 0, 1, false).
			AddItem(a.helpView.GetContainer(), 60, 0, true).
			AddItem(nil, 0, 1, false), 20, 0, true).
		AddItem(nil, 0, 1, false)

	a.tviewApp.SetRoot(modal, true)
	a.helpView.Show()
}
