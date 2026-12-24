# 歌单支持 Review 修复清单

- 分支：`feat/playlist-support`，commit `cea9883`，基线 `origin/main` = `d79635f`
- 结论：设计落地正确，`ui/app.go` 775 → 703 行，`go vet` 和 `go test -race ./...` 全绿。
- 需要修的问题共 2 个：1 个 CRITICAL，1 个 INFORMATIONAL。修完跑一遍本文末尾的验收命令。

## 问题 1（CRITICAL）：搜索框里输入 `L` 会弹出歌单窗口

### 现象

按 `/` 进入搜索框后，输入任何含大写 `L` 的关键词（例如 `La La Land`），第一个 `L` 不会出现在搜索框里，而是直接打开歌单弹窗。

### 根因

tview 的事件顺序是：先运行 app 级 `SetInputCapture`，再把事件交给焦点控件（`~/go/pkg/mod/github.com/rivo/tview@v0.0.0-20250625164341-a4a78f1e05cb/application.go:423`）。

`ui/components.go` 的 `setupGlobalInputHandler` 没有判断焦点，直接调用 `keyBindings.HandleKey(event)`。任何已绑定的字符都会被 `return nil` 吞掉，`searchInput` 收不到。本 PR 新增的 `L` 绑定（`ui/components.go:234`）只是最新添加的一个实例。

同一个问题早就存在，不在本 PR 范围内，但根因相同：`n l h p j k s r g G J K N P + = - _ , . ?` 这些字符在搜索框里全会触发动作。例如输入 `hello`，搜索框只会得到 `eo`，同时 `h` 和 `l` 会触发上一首 / 下一首。

### 修复

在 `ui/components.go` 的 `setupGlobalInputHandler` 中，把焦点判断放在两个 modal 判断（`helpView.IsActive()`、`playlistView.IsActive()`）之后、`keyBindings.HandleKey` 之前：

```go
// The search box must receive typing: the global bindings below would
// otherwise consume every bound rune (L, n, s, ...) before InputField sees it.
// ESC / Down / Tab are handled by searchInput's own InputCapture.
if a.tviewApp.GetFocus() == a.searchInput {
	return event
}
```

行为变化（都可以接受）：

- 搜索框内的 `ESC`、`↓`、`Tab` 继续由 `searchInput.SetInputCapture`（`ui/components.go:100-111`）处理，不受影响。
- 搜索框内的 `Ctrl+C` 现在交给 tview 默认行为（停止应用，`Run()` 返回，`main.go` 照常清理），不再经过 `handleExit`，结果相同。
- 焦点在搜索框但还没搜索过时按 `ESC`，以前会退出程序，现在只是把焦点移回列表。

### 要加的测试

在 `ui/app_test.go` 中新增：

```go
func TestSearchInputReceivesBoundRunes(t *testing.T) {
	a := newListTestApp()
	a.keyBindings = NewKeyBindingManager()
	a.setupInputHandlers()
	a.tviewApp.SetFocus(a.searchInput)

	capture := a.tviewApp.GetInputCapture()
	for _, r := range []rune{'L', 'n', 's', 'g', 'a'} {
		if capture(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)) == nil {
			t.Fatalf("rune %q consumed before reaching the search box", r)
		}
	}
}
```

说明：`newListTestApp` 没有 `keyBindings`，必须手动补上，否则 `setupKeyBindings` 会对 nil 调用。'a' 是对照组，它没有绑定。

### 验收标准

- `TestSearchInputReceivesBoundRunes` 通过。
- 手动：`/` 后输入 `La La Land`，搜索框显示完整文字，歌单弹窗不出现；按 `Enter` 能正常搜索。
- 焦点在歌曲列表时，`L` 仍然打开歌单弹窗，`n` / `s` 等按键照常工作。

## 问题 2（INFORMATIONAL）：打开歌单后搜索框残留旧文字

### 现象

搜索 `foo` 之后按 `L` 并 `Enter` 打开歌单，标题栏显示歌单名，搜索框里仍然显示 `foo`。

### 根因

`ui/playlists.go` 的 `applyPlaylist` 把 `isSearchMode` 置为 false，但没有清空 `searchInput`。只有 `clearSearch` 会清空。

### 修复

从 `clearSearch` 中抽出：

```go
func (a *App) resetSearchInput() {
	a.searchInput.SetText("")
	a.searchInput.SetFieldBackgroundColor(tcell.ColorDefault)
}
```

`clearSearch` 和 `applyPlaylist` 都调用它。

### 验收标准

- 搜索后打开歌单，搜索框为空。
- `TestClearSearchReturnsToLibrary`、`TestOpenPlaylistKeepsOrder` 继续通过。

## 可选：README 补一句

打开歌单会把排序切到 `Default`，之后按 `ESC` 回到曲库时，曲库也是按专辑顺序显示，而不是进入歌单前的排序。这是计划内行为，但 README 的 Sort 一行没有提到。在 `README.md` 的 `### Playlists` 末尾加一句即可：

```
Opening a playlist switches the sort mode to `Default`; press `s` to change it after returning to the library.
```

## 不要改动的部分

以下内容已核对过，修复时保持原样：

- `TestApplySearchResultIgnoresStale`、`TestGetCurrentPageData`、`TestPlayNextSongStopsAtEndOfLibrary`：与基线完全一致，不要修改。
- 删除 `TestClearSearchPrefersPendingRefresh` 属于计划内，它的不变量已经由 `TestClosePlaylistUsesLatestLibrary` 覆盖，不需要恢复。
- `library/subsonic.go` 的 `GetAllSongs` 按专辑索引写入结果切片，顺序稳定，`-race` 通过，不需要改回 channel。
- `ui/list.go` 的 `currentKind()` 由 `isSearchMode` 和 `playlist` 派生，不单独存储 `kind`。这是有意的，不要加字段。

## 完成标准

```bash
go vet ./... && go test -race ./...
```

全部通过，并且上述三个受保护的测试没有被改动（`git diff origin/main -- ui/app_test.go` 里不出现它们的函数体）。
