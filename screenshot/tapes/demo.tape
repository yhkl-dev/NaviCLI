# Short GIF for the top of the README: open the Albums tab, browse with
# cover preview, open an album, play. Run from the repository root:
# `make demo`.

Output screenshot/demo.gif

Set Shell "zsh"
Set FontSize 13
Set Width 1200
Set Height 680
Set LoopOffset 0

Type "clear && ./navicli"
Enter
Sleep 2s
Type "]"
Sleep 1s
# Albums tab: tab strip, album rows, and the left-panel cover preview.
Type "a"
Sleep 2s
Type "j"
Sleep 800ms
Type "j"
Sleep 800ms
Enter
Sleep 3s
# Back to the library; the now-playing panel is restored.
Escape
Sleep 500ms
Escape