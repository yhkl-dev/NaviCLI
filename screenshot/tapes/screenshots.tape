# Four stills for the README, captured in one session so the state is
# consistent. Run from the repository root: `make screenshots`.
# Screenshot paths are relative to the directory vhs is run from.

Set Shell "zsh"
Set FontSize 16
Set Width 1600
Set Height 940

Type "clear && ./navicli"
Enter
Sleep 3s
# Page 2: the first page of this library is all live recordings without
# artist/album tags; page 2 shows the two-line layout with real metadata.
Type "]"
Sleep 1.5s
# Library tab, idle: welcome panel and key hints.
Screenshot screenshot/library.png

Enter
Sleep 4s
# Now playing: cover art, metadata block, progress bar.
Screenshot screenshot/playing.png

Tab
Sleep 2s
# Playlists tab: tab strip highlighted, playlist rows, hint line.
Screenshot screenshot/playlists.png

Enter
Sleep 2s
# A playlist's tracks, title bar showing "Playlists > name".
Screenshot screenshot/playlist-open.png

Escape
Sleep 500ms
Escape
