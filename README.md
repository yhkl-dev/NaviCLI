# NaviCLI
[![Go](https://img.shields.io/github/go-mod/go-version/yhkl-dev/NaviCLI)](https://golang.org/)
[![Release](https://img.shields.io/github/v/release/yhkl-dev/NaviCLI)](https://github.com/yhkl-dev/NaviCLI/releases)
[![License](https://img.shields.io/github/license/yhkl-dev/NaviCLI)](LICENSE)

A lightweight command line music player for Navidrome, written in Go.

![NaviCLI demo: browse Albums with cover preview, open an album, play](./screenshot/demo.gif)

![NaviCLI: library](./screenshot/library.png)
![NaviCLI: now playing](./screenshot/playing.png)
![NaviCLI: playlists tab](./screenshot/playlists.png)
## Background
> I found that Feishin client is very slow on MacOS.
> To be honest, we don't need a GUI for listening to music.
> So I built this app to play Navidrome music from terminal.
> Hope you guys like it.

## Features

- Fast and lightweight, fetches your entire library concurrently
- Caches your library locally for instant restarts, refreshing in the background
- Streams original audio files — no forced mp3 transcoding
- Calm dark terminal UI with teal accent, braille cover art, and two-line song list
- Play/pause/skip with real-time progress bar and spinner
- Integrated search with in-place results (up to 100 matches)
- Browse and play server playlists (`Tab` / `L`, read-only)
- Browse and play server albums (`a`, read-only, cover-art preview, live filter)
- Volume control with visual bar
- Album cover art rendered as truecolor braille thumbnails
- Now Playing panel: cover art, track metadata, audio specs (format, bitrate, channels, size, plays)
- Sort modes: Random (shuffled) / Title / Artist / Album / Default (`s` key)
- Repeat mode: off / all / one (`r` key)
- Seek ±10s (`,` and `.` keys)
- Live connection status indicator
- Vim-style keyboard shortcuts (`j/k`, `gg/G`, `h/l`)
- Pagination with dynamic column widths
- Written in pure Go

## Installation

### Prerequisites
```bash
brew install mpv
```

### Install via Homebrew (Recommended)
```bash
# Add the tap
brew tap yhkl-dev/navicli

# Install navicli
brew install navicli

# Verify installation
navicli --help
```

To update NaviCLI in the future:
```bash
brew upgrade navicli
```

To uninstall:
```bash
brew uninstall navicli
brew untap yhkl-dev/navicli
```

### Install from Release
Download the latest pre-built binary from [Releases](https://github.com/yhkl-dev/NaviCLI/releases):

```bash
# For Apple Silicon (M1/M2/M3):
curl -L https://github.com/yhkl-dev/NaviCLI/releases/latest/download/navicli-darwin-arm64.tar.gz -o navicli.tar.gz
tar xzf navicli.tar.gz
chmod +x navicli
sudo mv navicli /usr/local/bin/
```

### Install for Linux
Download the latest pre-built binary from [Releases](https://github.com/yhkl-dev/NaviCLI/releases):

```bash
# For x86_64 (AMD64):
curl -L https://github.com/yhkl-dev/NaviCLI/releases/latest/download/navicli-linux-amd64.tar.gz -o navicli.tar.gz
tar xzf navicli.tar.gz
chmod +x navicli
sudo mv navicli /usr/local/bin/
```

**Prerequisite:** MPV must be installed:
```bash
# Debian/Ubuntu
sudo apt install mpv libmpv-dev

# Fedora
sudo dnf install mpv mpv-libs-devel

# Arch
sudo pacman -S mpv
```

**Troubleshooting:** If you see `error while loading shared libraries: libmpv.so.2` after installing the prerequisites, your system likely has `libmpv.so.1` while the pre-built binary was compiled against `libmpv.so.2`. This happens on Ubuntu 22.04 and older releases where the official `libmpv` package provides the older ABI version. As a workaround, create a symlink so the linker can resolve the library:

```bash
# Check which version you have
ldconfig -p | grep libmpv

# If only libmpv.so.1 is present, create a symlink
sudo ln -s /lib/x86_64-linux-gnu/libmpv.so.1 /lib/x86_64-linux-gnu/libmpv.so.2
sudo ldconfig
```

If the symlink causes issues, build from source instead — the local build will link against your system's `libmpv` version automatically.

### Install from Source (Go 1.24+ required)
```bash
git clone https://github.com/yhkl-dev/NaviCLI.git
cd NaviCLI
go build -o navicli .
sudo mv navicli /usr/local/bin/
```

### Install for Linux(Debian/Ubuntu)
```bash
sudo apt install libgl1-mesa-dev libglu1-mesa-dev freeglut3-dev libmpv-dev mpv

git clone https://github.com/yhkl-dev/NaviCLI.git
cd NaviCLI
go build -o navicli .
sudo mv navicli /usr/local/bin/
```

### Configuration
Create a config file at `~/.config/navicli/config.toml`:
```toml
[server]
url = "https://your-navidrome-server.com"
username = "your-username"
password = "your-password"
```

Optional settings (defaults shown):
```toml
[ui]
page_size = 20             # Songs per page
progress_bar_width = 30    # Progress bar width in characters

[player]
http_timeout = 30          # HTTP request timeout in seconds

[client]
id = "navicli"             # Client identifier sent to the server
api_version = "1.16.1"     # Subsonic API version
```

The legacy path `~/.config/config.toml` is also supported for backward compatibility.

## Usage
```bash
navicli
```

### Keyboard Shortcuts

**Playback Controls:**
- `Space`: Play/Pause
- `n` / `N` / `l`: Next track
- `p` / `P` / `h`: Previous track
- `→`: Next track (arrow)
- `←`: Previous track (arrow)
- `+` / `=`: Volume up (+5%)
- `-` / `_`: Volume down (-5%)
- `,` / `.`: Seek -10s / +10s
- `r`: Cycle repeat mode (off / all / one)

**Navigation (Vim-style):**
- `j` / `↓`: Move down in list
- `k` / `↑`: Move up in list
- `J` / `PgDn`: Next page
- `K` / `PgUp`: Previous page
- `>` / `]`: Next page (alternative)
- `<` / `[`: Previous page (alternative)
- `gg`: Go to first page
- `G`: Go to last page

**Sort:**
- `s`: Cycle sort mode (Random / Title / Artist / Album / Default)

**Search & Info:**
- `/`: Open search (on the Albums page: filter albums)
- `Tab`: Cycle Library / Albums / Playlists
- `a`: Browse Albums
- `L`: Playlists
- `?`: Show help panel
- `ESC`: Back one level: close help / leave Albums or Playlists page / clear search / exit
- `Ctrl+C`: Force quit

### Search

1. Press `/` to open the search box at the top
2. Type keywords to search
3. Press `Enter` to execute search
4. Results display in the main list
5. Use `↑↓` keys to select and `Enter` to play
6. Press `ESC` to clear search and restore original list
7. Press `Tab` or `↓` to switch focus from search box to list

### Playlists

1. Press `L` (or keep pressing `Tab`: Library → Albums → Playlists) to
   switch to the Playlists page
2. Move with `j`/`k`; press `Enter` to open a playlist
3. The right panel switches to the playlist's tracks and the title bar
   shows `Playlists › <name>`; playback follows the playlist order
4. Press `s` to shuffle; cycling back to `Default` restores the playlist order
5. Press `ESC` to return to the library

![NaviCLI: a playlist's tracks](./screenshot/playlist-open.png)

Playlist support is read-only for now: creating, editing, or reordering
playlists is not supported yet. Opening a playlist switches the sort mode
to `Default`; press `s` to change it after returning to the library.

The Playlists page lists each playlist with its song count and total duration
(plus the owner when it belongs to someone else), and a hint line at the bottom.

### Albums

1. Press `a` to open the Albums page
2. Move with `j`/`k`; the left panel previews the highlighted album's cover
   art (braille thumbnail) and metadata
3. Press `/` to filter by artist or name — filtering is local and instant;
   `ESC` in the filter box clears it
4. Press `Enter` to open an album — the right panel switches to its tracks and
   the title bar shows `Albums › <name>`; playback follows the album order
5. Press `ESC` to return to the library, or `Tab` to jump to the Playlists page

![NaviCLI: albums tab](./screenshot/albums.png)

Album support is read-only, like playlists. The album list costs no extra
network requests: album metadata is captured during the library scan and held
in memory, so the page opens instantly. Servers without cover art degrade to a
text-only preview.

### Display Information

When playing, the Now Playing panel shows:
- Album cover art (truecolor braille thumbnail)
- Song title (bold)
- Artist, album, format, sample rate, bitrate, channels, file size, play count (one field per line)
- Connection status dot (teal = connected, red = disconnected)
- Repeat mode indicator (shown in the title bar)

The title bar above the song list has three tabs, `Library`, `Albums`, and
`Playlists`; the active one is highlighted in teal. It also shows what the
Library tab is displaying (`› Search`, `› <album name>`, or
`› <playlist name>`), the current page, the song count, and the sort mode.

The song list shows two lines per song:
- Title (bold) + duration (right-aligned)
- Artist · album (dim, indented)

The bottom bar shows a progress bar, current/total time, volume bar, and playback status.

## Development
```bash
# Build
go build -o navicli .

# Run tests
go test ./...

# Regenerate README screenshots (needs `brew install vhs`)
make screenshots demo
```

## Roadmap
- [x] Publish to Homebrew
- [ ] Add lyrics support
- [x] Add playlist support (read-only: browse and play)
- [x] Add album support (read-only: browse, cover preview, play)
- [ ] Add favorites/bookmarking
- [x] Add shuffle/repeat modes
- [x] Cross-platform builds (Linux)
- [ ] Cross-platform builds (Windows)

## Contributing
PRs are welcome! Please open an issue first to discuss what you'd like to change.

## License
[MIT](LICENSE)
