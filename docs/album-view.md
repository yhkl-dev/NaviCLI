# Album View — Implementation Document

Status: implemented on branch feat/album-view (Rev 2–4 designs).
Base commit: `d0a39bf` (v2.2.8). File/line references anchor to this commit.
Rev 2 (2026-12-27): cover preview caches bounded rendered text instead of
decoded images (Section 6.5); `fetchAlbums` album type pinned to
`alphabeticalByName`; Section 1 row format aligned with Section 6.4;
`a`-key registration check added to Section 7.7.
Rev 3 (2026-12-27, user-approved): Tab/Backtab join the three-tab cycle —
bound to `showAlbums` together with `a`; the "playlists" binding keeps `L`
only. Section 7.7's "do not bind Tab to albums" is superseded.
Rev 4 (2026-12-27, user-approved): album search via local filtering — the
Albums page gains its own filter box; `/` focuses it (no page switch); typing
filters the in-memory list live. Section 2's "album search" exclusion and
Section 6.3's `/` routing are superseded.

Implementer may change nothing about the design decisions below without approval. Implied patterns (naming, layout, error strings) must match the existing code.

---

## 1. Goal

Add a third tab, **Albums**, to the right panel of the TUI. It lists the
server's albums — main text `Artist — Name`, secondary text `N songs` (the
exact format is fixed in Section 6.4) — previews the highlighted album's cover
art in the left status panel, and opens an album with Enter — its tracks then
take over the main song table, with sorting, paging, and playback reusing the
exact same path playlists use (#20).

Read-only, like playlists: no editing, no creating, no deleting.

## 2. Out of scope

- Cover-art grid or thumbnails in the album list (possible v2)
- Genre/year filtering (album search via local filter landed in Rev 4)
- Album/playlist write operations
- Persisting the album list to disk (memory-cache only)
- Any change to the songs page, search, or playlist behavior

## 3. Why this design (summary)

Every server API needed already exists in the client:

- `subsonic.Client.GetAlbumList2(type, size, offset)` — `subsonic/player.go:124`
- `subsonic.Client.GetAlbum(id)` — `subsonic/player.go` (returns `[]Song`)

`GetAllSongs()` already paginates `getAlbumList2` for the full library scan
(`library/subsonic.go:52`) and throws away everything but `{id, name}`. This
feature captures the full album metadata during that scan, caches it in memory,
and the Albums tab then costs **zero network requests** on open.

The playlist feature (`ui/playlists.go`, PR #20) proves the entire UI pattern:
list page → background fetch with seq-guard → Enter opens → tracks installed
into the shared list model. AlbumView is a sibling of PlaylistView, not a new
architecture.

## 4. Data model

### 4.1 `subsonic/model.go` — extend `AlbumID3` (line 17)

```go
type AlbumID3 struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Artist    string `json:"artist"`
	SongCount int    `json:"songCount"`
	CoverArt  string `json:"coverArt"`
}
```

`coverArt` is optional per the Subsonic API; absent means empty string, and the
UI degrades to a text-only preview (Section 8). No other change to this file.

### 4.2 `domain/models.go` — new `Album`

Place after the `Playlist` struct:

```go
// Album is a read-only view of a server album: browse, preview, and play.
type Album struct {
	ID        string
	Name      string
	Artist    string
	SongCount int
	CoverArt  string
}
```

### 4.3 `library/interface.go` — extend `Library`

```go
GetAlbums() ([]domain.Album, error)
GetAlbum(id string) ([]domain.Song, error)
```

## 5. Library layer (`library/subsonic.go`)

### 5.1 Cache field

```go
type SubsonicLibrary struct {
	client *subsonic.Client
	cache  *songCache

	albumsMu sync.RWMutex // guards albums
	albums   []domain.Album
}
```

### 5.2 `GetAllSongs` captures album metadata

In the pagination loop (currently `library/subsonic.go:52`), the `albumRef`
struct is replaced by full capture into `[]domain.Album`:

- Each batch item `a` appends `domain.Album{ID: a.ID, Name: a.Name, Artist: a.Artist, SongCount: a.SongCount, CoverArt: a.CoverArt}`.
- After the loop completes, store the slice in `s.albums` under `albumsMu.Lock`.
- If the loop errors, do **not** store (partial data must not look final).
- The songs-fetching workers that followed `albumRef` remain unchanged in
  behavior; they only consumed `id`/`name` and can keep doing so.

### 5.3 `GetAlbums` — cache-first

```go
// GetAlbums returns the full album list in server (alphabetical) order.
// It is served from the in-memory cache populated by GetAllSongs; only when
// the cache is empty does it fetch from the server.
func (s *SubsonicLibrary) GetAlbums() ([]domain.Album, error) {
	s.albumsMu.RLock()
	if len(s.albums) > 0 {
		out := append([]domain.Album(nil), s.albums...)
		s.albumsMu.RUnlock()
		return out, nil
	}
	s.albumsMu.RUnlock()

	s.albumsMu.Lock()
	defer s.albumsMu.Unlock()
	// Double-checked: a concurrent GetAllSongs may have filled it.
	if len(s.albums) > 0 {
		return append([]domain.Album(nil), s.albums...), nil
	}
	albums, err := fetchAlbums(s.client)
	if err != nil {
		return nil, err
	}
	s.albums = albums
	return append([]domain.Album(nil), s.albums...), nil
}

// fetchAlbums paginates getAlbumList2 with type "alphabeticalByName" — the
// exact type GetAllSongs uses (library/subsonic.go:52) — so a cold-cache
// fetch and a scan-populated cache return albums in the same order. Same
// shape as the existing loop in GetAllSongs: batchSize 50, offset +=
// len(batch), stop on a short or empty batch. Errors are wrapped:
// fmt.Errorf("getAlbumList2: %w", err).
```

Requirements:

- Return a **copy** every time (callers must be able to mutate / the ui slice
  must not alias internals).
- Keep `batchSize = 50` matching the existing constant in `GetAllSongs`
  (extract to a package const if that reads better; do not change the value).
- Two concurrent `GetAlbums` calls on a cold cache may both fetch; last write
  wins. Acceptable — same data. Document it in a comment.

### 5.4 `GetAlbum`

```go
func (s *SubsonicLibrary) GetAlbum(id string) ([]domain.Song, error) {
	songs, err := s.client.GetAlbum(id)
	if err != nil {
		return nil, fmt.Errorf("getAlbum: %w", err)
	}
	return convertToDomainSongs(songs), nil
}
```

Use the existing `convertToDomainSongs` helper (the one `GetPlaylist`
uses, `library/subsonic.go`). Do not hand-roll field-by-field mapping.

## 6. UI — `ui/albums.go` (new file)

`AlbumView` mirrors `PlaylistView` (`ui/playlists.go`) field-for-field in
structure. Read `ui/playlists.go` first; every pattern named below comes from
there.

```go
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
	previewSeq uint64 // current highlighted album; stale fetches are dropped
}

// coverKey identifies one cached cover rendering: the cover art ID plus the
// terminal cell width it was rendered at.
type coverKey struct {
	id   string
	cols int
}
```

### 6.1 Construction (`NewAlbumView`)

Copy `NewPlaylistView` (`ui/playlists.go:26`):

- `tview.NewList()` with the same color calls (`colFg`, `colFgDim`,
  `colSelection`), `ShowSecondaryText(true)`, `SetHighlightFullLine(true)`.
- `SetSelectedFunc(pv.openSelected)` — Enter opens the album.
- `SetChangedFunc(...)` — highlight change triggers preview (Section 6.5).
- Rev 4: `searchInput` mirrors the songs-page search box (same styling, same
  `"/ "` label, placeholder `filter albums`); `SetChangedFunc(applyFilter)`
  filters live; Enter hands focus to the list.
- Hint text: `"[" + tagFgFaint + "]  Enter open · / filter · Tab playlists · ESC back[-]"`.

### 6.2 `Show` / `Close` / `IsActive`

Exactly the `Show`/`Close` contract of PlaylistView, with these differences:

- `Show`: switch `a.rightPages` to page `"albums"`, focus `pv.list`, reset the
  filter (`searchInput.SetText("")` triggers `changed`, so a stale filter
  never survives a reopen), `load()`, `a.updateSortTitle()`.
- `Close`: `isActive = false`, bump `previewSeq` (cancels in-flight preview
  fetches), switch `rightPages` to `"songs"`, focus `a.songTable`,
  restore the left panel with `a.statusBar.SetText(a.nowPlayingText())`,
  then `a.updateSortTitle()`.

The restore in `Close` is mandatory: the preview overwrites the "Now playing"
panel while the tab is open; closing must put the real now-playing text back.

### 6.3 `HandleKey`

Copy the routing of `PlaylistView.HandleKey` (`ui/playlists.go:71`), with this
table:

| Key | Action |
|---|---|
| ESC | `Close()` — back to songs page |
| Tab / Backtab | `Close()`, then `pv.app.playlistView.Show()` — next tab |
| `a` | `Close()` — toggle off, back to songs page |
| `L` | `Close()`, then `pv.app.playlistView.Show()` — same as Tab |
| `/` | focus `pv.searchInput` — the album page's own filter (Rev 4; stays on the page) |
| `?` | `a.showHelp()` — global help |
| `j` / `k` | re-emit as `tcell.KeyDown` / `tcell.KeyUp` |
| everything else | return the event unchanged (tview List handles arrows, PgUp/PgDn, Home/End) |

Rev 4 — input-focus branch, checked **before** the table: while
`GetFocus() == pv.searchInput`, the box receives typing — `ESC` clears the
filter and returns focus to the list (it must **not** close the tab),
`Down`/`Tab` hand over to the list, everything else falls through to the
InputField. This mirrors the songs page's `setupSearchInput` capture.

### 6.4 `load` / `render` / `openSelected` / `openAlbum` / `applyAlbum`

- `load`: identical to `PlaylistView.load` — nil-library guard ("No server"),
  `loadSeq++`, clear, "Loading...", background `a.library.GetAlbums()`,
  `QueueUpdateDraw` with seq check, error row `"Failed: " + err.Error()`.
- `render` (Rev 4: filtered): skips albums whose lowercased Artist and Name
  both miss the lowercased, trimmed `filter`; builds `shown` — exactly the
  rows on screen — and appends rows. Main text:
  `"  " + Artist + " — " + Name` (exactly this format, two-space indent,
  em dash, one space each side). Secondary text: `fmt.Sprintf("%d songs",
  SongCount)`. No owner column (albums have no owner). No ▶ marker (albums are
  not "current"; the now-playing cover stays in the left panel). Zero matches:
  a single `"No matches"` row — a placeholder, not an album (`shown` stays
  empty, so open/preview no-op on it).
- `applyFilter(text)`: stores `strings.ToLower(strings.TrimSpace(text))` and
  re-renders when loaded. Filtering is synchronous — the list is already in
  memory, no seq guard needed.
- `openSelected(index, _, _, _)`: nil-guard if `!loaded || index >= len(shown)`,
  then `Close()` and `openAlbum(shown[index])`. Rev 4: index into `shown`, not
  `albums` — a filtered row's index is not the unfiltered list position.
- `openAlbum`: mirror `openPlaylist` (`ui/playlists.go:179`) — `openSeq++`,
  background `a.library.GetAlbum(id)`, error → status bar
  `"[" + tagDanger + "]Failed to open album: " + err.Error()`, success →
  `a.applyAlbum(&al, songs)`.
- `applyAlbum`: mirror `applyPlaylist` (`ui/playlists.go:209`) exactly:
  clear search mode, `searchSeq++`, reset search input, set `sortMode` to
  `len(sortModes) - 1` (Default, so the album plays in its own order), then
  `a.showList(songs, /* playlist */ nil)` **plus the new album argument**
  (see Section 7.4).
- `clearItems`: copy the loop from PlaylistView (tview List has no bulk clear).

### 6.5 Cover preview

Goal: while the user moves the highlight, the left status panel shows that
album's braille cover + metadata instead of the now-playing panel.

**Cache rendered text, not images.** The panel displays strings; the decoded
`image.Image` is only an intermediate product of producing one. A 500×500
cover decodes to roughly 1 MB of pixels but renders to a ~9 KB string at
cols ≤ 24 (`renderCoverImage` clamps to 8..24). Caching images multiplies
memory by ~100× to save 1–5 ms of re-render on a hit. Caching the string
makes the cache *the* render memo: a hit needs no separate memo fields, and
no decoded image outlives the goroutine that produced it. `ui/albums.go`
imports neither `image` nor `image/jpeg`.

State: `coverCache map[coverKey]string` (Section 6) plus `previewSeq` to drop
stale fetches. Bounded by **clear-on-full, not LRU**:

```go
// coverCacheMax bounds the preview cache at roughly 4.5 MB (512 × ~9 KB).
// Browsing benefits from recent entries; a full cache is dropped wholesale —
// the re-fetch cost is one request per album, and LRU bookkeeping buys
// nothing here.
const coverCacheMax = 512
```

`SetChangedFunc(index, _, _, _)`:

1. If `!loaded` or index out of range: return.
2. `al := pv.shown[index]` (Rev 4: the filtered row, not the unfiltered list);
   `previewSeq++` and take the new seq value.
3. Build the preview text **synchronously** and
   `a.statusBar.SetText(...)` immediately — the UI never blocks on the
   network:
   - Cache hit for `(al.CoverArt, a.coverCols())` under `previewMu.RLock`:
     cover string + blank line + metadata lines.
   - Else: metadata lines only (this is also the entire preview when the
     background fetch fails or the server omits `coverArt`).
   - Metadata: line 1 `Artist`, line 2 `Name` (reuse `FormatSongInfo`-style
     coloring from `ui/formatters.go` — read it and mirror; bold name). If
     `Artist` is empty, skip line 1.
4. If `al.CoverArt == ""`, or step 3 hit the cache: return.
5. Background goroutine: `fetchCover(a.library.GetCoverArtURL(al.CoverArt))`
   (existing helper, `ui/cover.go:23`, 4 MB cap, 8 s timeout — reuse it).
   On error: return silently (preview stays text-only).
   On success: `renderCoverImage(img, cols)` with `cols := a.coverCols()`
   (probing terminal width off the UI goroutine is an established pattern —
   `loadCoverArt` does the same via `nowPlayingText`), then under
   `previewMu`: if the cache is at `coverCacheMax`, replace it with a fresh
   map; store the string under `(al.CoverArt, cols)`. Then `QueueUpdateDraw`
   one block that re-checks `previewSeq` and `isActive`, rebuilds the preview
   text (the cache now hits), and `a.statusBar.SetText(...)`.
   Extract the store step as a small `storeCover(id string, cols int,
   text string)` method so Section 10.2's bound test can exercise it
   directly.

**Resize behavior:** the cache key includes `cols`, so a terminal resize
misses every entry and covers re-fetch on the next highlight move. Accepted:
resize is rare in a TUI, and surviving it would require caching decoded
images — the exact cost this design avoids. Document as a comment on
`showPreview`.

Col width: reuse `a.coverCols()` (`ui/cover.go`, already clones terminal-width
probing + caching). Do not duplicate it.

Interaction with the normal cover path — **by design, there is none, and the
two paths are not unified.** `loadCoverArt` (`ui/cover.go:253`) is shipped,
tested, and naturally single-slot (one song plays at a time); rewriting it to
share this cache would change tested code for zero user value. `App`'s
`coverImg`/`coverReq`/`coverRendered*` fields are untouched. The only shared
resources are the stateless helpers (`fetchCover`, `renderCoverImage`,
`coverCols`, `coverClient`) and the statusBar itself.

**Two seqs, not one** — `coverReq` (App) and `previewSeq` (AlbumView) guard
different pipelines and must stay separate. A single shared counter breaks the
ownership rule below: a song change starts a cover fetch (seq=N), the user
moves the highlight (seq=N+1), the song-change fetch completes and is dropped
as stale — the panel never shows now playing. Separate counters keep each
pipeline's latest request alive; the last writer to the statusBar wins.

Known cosmetic race (accepted, no fix): a preview fetch completing *after* a
now-playing write briefly re-shows the album preview over now playing. It
self-heals on the next highlight move or song change; a third counter to
suppress it would cost more than the flicker.

Status bar ownership rule — document it as a comment on `showPreview`:
while the Albums tab is active, the preview owns the status bar; the
song-change paths (`ui/components.go`, the two
`a.statusBar.SetText(a.nowPlaying(...))` calls) may overwrite it at any time
(now playing always wins), and the preview is then re-shown on the next
highlight change. `Close` always restores now playing.

## 7. App wiring

### 7.1 `ui/app.go` — field

Next to `playlistView` (line 52):

```go
playlistView *PlaylistView
albumView    *AlbumView
// playlist is non-nil while a playlist is on screen; album likewise.
playlist *domain.Playlist
album    *domain.Album
```

### 7.2 `ui/components.go` — `createHomepage`

- After `a.playlistView = NewPlaylistView(a)` (line 46):
  `a.albumView = NewAlbumView(a)`.
- Add the third page after the `"playlists"` page (line 73). Rev 4: the
  albums page carries the filter box, same Flex shape as the songs page
  (1-row spacer, input, 1-row spacer, list, 1-row hint):

```go
a.rightPages.AddPage("albums", tview.NewFlex().
	SetDirection(tview.FlexRow).
	AddItem(nil, 1, 0, false).
	AddItem(a.albumView.searchInput, 1, 0, false).
	AddItem(nil, 1, 0, false).
	AddItem(a.albumView.list, 0, 1, true).
	AddItem(a.albumView.hint, 1, 0, false), true, false)
```

### 7.3 `ui/components.go` — global input capture

In `setupGlobalInputHandler`, directly after the playlist block (the
`if a.playlistView != nil && a.playlistView.IsActive()` guard, ~line 290),
add the same guard for the album view:

```go
if a.albumView != nil && a.albumView.IsActive() {
	return a.albumView.HandleKey(event)
}
```

Order matters: playlist guard first (they are never both active).

### 7.4 `ui/list.go` — list model

- Add `listAlbum` to the `listKind` enum (after `listPlaylist`, line 28).
- `currentKind()` (line 32): add

```go
if a.album != nil {
	return listAlbum
}
```

  above the playlist check.
- `tabStrip()` (line 54): three labels:

```go
func (a *App) tabStrip() string {
	albumsActive := (a.albumView != nil && a.albumView.IsActive()) || a.currentKind() == listAlbum
	playlistsActive := (a.playlistView != nil && a.playlistView.IsActive()) || a.currentKind() == listPlaylist
	libActive := !albumsActive && !playlistsActive
	return tabLabel("Library", libActive) + "  " +
		tabLabel("Albums", albumsActive) + "  " +
		tabLabel("Playlists", playlistsActive)
}
```

- `contextLabel()` (line 59): add an album branch mirroring the playlist
  branch — truncated album name. Read the existing playlist branch and match
  its exact truncation behavior (16 runes).
- `showList` (the shared install path) gains one parameter
  `album *domain.Album` (playlist callers pass `nil`, album callers pass the
  opened album). Inside, set `a.playlist` / `a.album` consistently: exactly
  one of the two is non-nil after a `showList` call. Read `applyPlaylist`'s
  call site (`ui/playlists.go:216`) and update it.

### 7.5 `ui/playlists.go` — small changes

- `PlaylistView.HandleKey`: add a case `event.Rune() == 'a'`: `pv.Close()`
  then `pv.app.albumView.Show()` — while the playlists page is active, `a`
  jumps directly to Albums. (Without this, `a` is swallowed by the modal
  capture and does nothing, which feels broken next to Tab.)
- `applyPlaylist`'s `showList` call gains the new `nil` album argument
  (Section 7.4).

### 7.6 New toggle: `showAlbums`

Mirror `showPlaylists` (`ui/playlists.go:164`) in `ui/albums.go`:

```go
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
```

### 7.7 `ui/components.go` — keybinding registration

Rev 3 (user-approved): Tab/Backtab advance the three-tab strip
(Library → Albums → Playlists → Library). The global handler only reaches
this from the songs page — the album and playlist modals intercept Tab in
their own HandleKey (Sections 6.3 / 7.5) — so from the songs page the next
stop is Albums. Bind Tab/Backtab and `a` to the same action:

```go
km.RegisterKeyBinding(
	KeyAction{name: "albums", handler: a.showAlbums},
	[]tcell.Key{tcell.KeyTab, tcell.KeyBacktab},
	[]rune{'a'},
)
```

The `"playlists"` binding keeps `L` only (no keys); `L` from the songs page
still jumps straight to Playlists.

Before registering, confirm `a` is not already bound elsewhere
(`grep -rn "rune{'a'}" ui/`): playlists are read-only so no conflict is
expected — verify, don't assume.

### 7.8 `ui/help.go`

Update the navigation keys section (line 54 area), Rev 3 wording: `Tab` →
"Cycle Library / Albums / Playlists", `a` → "Browse Albums", `L` →
"Playlists". Match the existing formatting exactly (12-cell key column).

## 8. Error handling matrix

| Failure | Behavior |
|---|---|
| No library wired (tests, early startup) | Lists show single "No server" row; Enter is a no-op |
| `GetAlbums` network/HTTP error | Row `"Failed: " + err.Error()`; Enter no-op; retry on next Show |
| `GetAlbum(id)` error | Status bar `[tagDanger]Failed to open album: <err>`; user stays on songs page. `log.Printf("open album %s: %v", ...)` mirroring `ui/playlists.go:186` |
| Cover fetch error / timeout | Silent; preview stays text-only. No error row — cover is decorative |
| Server omits `coverArt` | Empty string; preview is text-only by the `CoverArt == ""` branch |
| Stale async response (list, tracks, cover) | Dropped by `loadSeq` / `openSeq` / `previewSeq`; UI shows the newest state |
| `GetAlbum` returns songs without album order info | Not handled specially: Default sort plays them in the order returned, same guarantee playlists give |

Invalid-input cases (Rev 4): the filter box accepts any text; zero matches
render a single `"No matches"` row and Enter on it is a no-op. No other input
exists on this tab.

## 9. Concurrency rules (invariants)

These are the invariants the existing code lives by; the new code must keep
all of them:

1. tview widgets are only touched via the UI goroutine or
   `a.tviewApp.QueueUpdateDraw`.
2. `isActive`, `albums`, `loaded` are UI-goroutine-only, read inside
   handle/queue callbacks only.
3. `loadSeq`/`openSeq`/`previewSeq` increments happen on the UI goroutine;
   checks happen inside the queue callback / under the mutex. Late responses
   are dropped, never applied. `previewSeq` stays independent of App's
   `coverReq` by design (Section 6.5).
4. `albumsMu` guards the library cache; returned slices are copies.
5. `previewMu` guards `coverCache` in AlbumView; the statusBar write happens
   through the UI goroutine.
6. `songsMu` continues to guard `librarySongs`/`sourceSongs`/`totalSongs`/
   `sortMode` exactly as today; `applyAlbum` takes it the same way
   `applyPlaylist` does.

## 10. Test plan (write tests first, TDD)

All Go tests: table-driven, run with `-race`, keep `ui` and `library` package
coverage at or above today's level (`go test -cover ./...` must not regress).

### 10.1 `library/subsonic_test.go`

Fixture first: extend `albumListJSON` (line 24) to include `"coverArt"` in
each album object. The existing tests keep passing unchanged.

- `TestGetAlbumsFromCache`: call `GetAllSongs` first (populates cache), then
  `GetAlbums` — assert 3 albums in order with Name/Artist/SongCount/CoverArt;
  assert the count of `getAlbumList2` requests in the test handler did **not**
  increase (true cache hit).
- `TestGetAlbumsFetchesWhenCold`: fresh library, call `GetAlbums` directly —
  pagination works; use the same 50+1 handler pattern as the existing paging
  test (~line 79), assert the final short batch ends the loop, assert full
  count.
- `TestGetAlbumsReturnsCopy`: mutate element 0 of the returned slice; call
  again; assert unchanged.
- `TestGetAlbumsError`: handler returns HTTP 500; assert error wraps
  `getAlbumList2` (the existing test helpers' error style).
- `TestGetAlbum`: handler matches `getAlbum` path, returns an album JSON;
  assert converted songs, error propagation on 500, error wraps context.

### 10.2 `ui/albums_test.go` (new)

Mirror the structure and harness of `ui/playlists_test.go` (fake library,
constructed `App`). Named cases:

- `TestAlbumViewShowLoadsAlbums`: Show → "Loading..." then rows render;
  main text format `  Artist — Name` asserted verbatim; secondary `N songs`.
- `TestAlbumViewShowNoLibrary`: no library: "No server" row, Enter no-op.
- `TestAlbumViewShowError`: failing fake → single `Failed:` row.
- `TestAlbumSearchFiltersList`: live filtering — artist match, name match,
  trimmed/case-folded query; opening the filtered row opens the filtered
  album (shown indexing, not the unfiltered position).
- `TestAlbumSearchNoMatches`: query with no hit → single `"No matches"` row;
  Enter on it is a no-op.
- `TestAlbumSearchSlashFocusesInput`: `/` focuses the album filter and stays
  on the page (Rev 4 routing).
- `TestAlbumSearchEscapeClearsFilter`: type through `searchInput.SetText`
  (the real path — `SetText` fires `changed`), then ESC in the box clears the
  filter and returns focus to the list without closing the tab; a second ESC
  closes it.
- `TestAlbumViewEnterOpensAlbum`: Enter on row 0 → albums page closes,
  song table shows the album's tracks in server order, `app.album` non-nil,
  `tabStrip()` marks Albums active, sort mode is Default.
- `TestAlbumViewEscapeCloses`: ESC returns to songs page, `IsActive` false,
  statusBar restored to now-playing text (fake a current song first, then
  assert restore).
- `TestAlbumViewTabGoesToPlaylists`: Tab switches to the playlists page
  (PlaylistView.IsActive true).
- `TestAlbumViewAKeyToggles`: `showAlbums` on → IsActive; `showAlbums` again
  → closed.
- `TestAlbumViewPreviewTextOnly`: fake album has `CoverArt == ""`;
  `SetChangedFunc` fires; statusBar text contains Artist and Name; no HTTP
  call possible (fake library has no URL) — test proves the no-network path.
- `TestAlbumViewPreviewWithCachedCover`: seed `coverCache` with a rendered
  string under the album's `(CoverArt, cols)` key, fire change, assert
  statusBar text contains the cached string plus metadata. No fetch occurs —
  the fake library has no URL, so a passing test proves the cache-hit path
  needs neither network nor decode.
- `TestAlbumViewPreviewCacheMissTextFirst`: album has `CoverArt` set, cache
  empty; fire change → statusBar shows metadata only immediately (UI never
  blocks); the background fetch fails against the URL-less fake library →
  preview stays text-only, no panic.
- `TestAlbumCoverCacheBounded`: call `storeCover` `coverCacheMax` + 1 times
  with distinct keys; assert the cache never exceeds `coverCacheMax` and
  lookups after a reset still work.
- `TestAlbumViewStalePreviewDropped`: bump `previewSeq` between trigger and
  queue callback; assert statusBar unchanged (mirror the coverReq test style
  in `ui/cover_test.go` if one exists).
- `TestAlbumTracksBackToLibrary`: album tracks on screen (`listAlbum` kind),
  ESC → `returnToLibrary`, `currentKind() == listLibrary`.
- `TestTabStripThreeTabs`: Library/Albums/Playlists states across page
  switches and kinds — update the existing tabStrip tests in `ui/app_test.go`
  (they assert the two-tab text today and must be updated, not deleted).

### 10.3 Existing tests

Every existing test must pass untouched except:
- tabStrip assertions (two → three tabs),
- `showList` call sites at compile-time (the new parameter),
- help text (if a test asserts the full help output).

## 11. Verification

```bash
gofmt -l .            # empty output
go vet ./...
go build ./...
go test -race ./...
go test -cover ./...  # ui + library coverage must not regress
```

Manual acceptance (real server, terminal):

1. `a` opens Albums tab; list shows `Artist — Name` with secondary `N songs`,
   alphabetical.
2. Second `a` closes it; now-playing text intact in left panel.
3. Highlight move: left panel shows album cover (braille) + artist/name.
   Server without cover art: text-only, no flicker, no error.
4. Tab cycles the three tabs (Library → Albums → Playlists → Library);
   L inside Playlists still closes it; `/` from Albums focuses the album
   filter.
5. Enter opens album: songs table shows tracks in album order; playback walks
   them sequentially (play first track — confirm auto-play matches playlist).
6. ESC from album tracks returns to Library with search box cleared.
7. While Albums tab open, a song change overwrites the preview (now playing
   wins); next highlight move re-shows the preview.
8. Offline server: Albums tab shows `Failed:` row, app does not crash; retry
   works after reconnect.
9. Terminal resize while preview visible: no panic; after the resize, moving
   the highlight renders the preview at the new width (see the resize note in
   Section 6.5).
10. `/` on the Albums page focuses the filter; typing narrows the list live
    (artist or name substring, case-insensitive); ESC in the box clears it
    without closing the tab; a query with no hit shows `"No matches"`;
    reopening the tab resets the filter.

## 12. Rollback

Pure UI/library increment. No persisted state, no config, no new external
dependency. Rollback = `git revert` of the feature commit(s); the song cache
on disk (`library/cache.go`) is unaffected. Cover cache is in-memory only.

## 13. Follow-through

- Update README: the key table (add `a`) and the feature list; refresh the
  screenshot set if README covers tabs (see recent commit `2d35734` for how
  screenshots are maintained). Do this in the same PR.
- Bump VERSION + tag per the project's release cadence (see recent commits).

## 14. Implementation order

1. `subsonic/model.go` `CoverArt` field + fixture updates (red tests still
   compile)
2. `domain.Album` + `Library` interface methods
3. Library layer: cache capture, `GetAlbums`, `GetAlbum` — **with
   10.1 tests first, pass them**
4. `ui/list.go`: `listAlbum`, `album` field, `showList` parameter,
   tabStrip/contextLabel — update affected existing tests
5. `ui/albums.go`: list page without preview (Show/Close/load/render/open/
   key routing) — 10.2 tests for these, pass them
6. Cover preview (Section 6.5) — 10.2 preview tests, pass them
7. Wiring: pages, input-capture guard, keybinding, help text
8. Full verification (Section 11), manual acceptance, README, version bump
9. Album search (Rev 4): filter box on the page, live `applyFilter`, `shown`
   slice, input-focus routing in HandleKey — 10.2 search tests, pass them