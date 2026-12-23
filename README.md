# Folio

English | [简体中文](README.zh-CN.md)

A lightweight, **lazygit-style** terminal file workbench for Windows PowerShell 7 and remote SSH sessions.

Built with Go + [Bubble Tea](https://github.com/charmbracelet/bubbletea) + [Lip Gloss](https://github.com/charmbracelet/lipgloss), Folio launches in milliseconds directly inside your terminal, adapts cleanly from desktop monitors to narrow phone/tablet Termux SSH windows, and turns everyday Windows file organization into effortless single-key workflows.

> Developed with **Gemini Helium XHigh**.

## Features

- **Lazygit-Style Multi-Panel UI**: Border-embedded panel titles (`[1] 书签`, `[2] 文件列表`, `[3] 预览`), crisp focus highlighting, transparent background blending, and automatic 3 / 2 / 1-column responsive layouts.
- **Zero-Glitch Typography**: Uses pure single-width Unicode geometric glyphs by default (optional Nerd Font mode via `i`), preventing CJK or emoji border drift across Windows Terminal and Termux.
- **Smart Preview & Built-in Fullscreen Reader**:
  - **Markdown (`.md`)**: Native terminal rendering via `glamour`
  - **Code & Text**: Syntax highlighting via `chroma`
  - **PDF (`.pdf`) & Office (`.docx`, `.xlsx`, `.pptx`)**: Pure-Go text extraction for instant terminal reading
  - **Archives (`.zip`, `.tar.gz`)**: Inspect internal contents without extracting
  - **Windows Shortcuts (`.lnk`)**: Pure-Go binary parser showing real targets & broken-link status; moving/renaming touches only the `.lnk` itself
  - **Images**: Dimensions & format metadata
- **SSH-Aware Workflow**: Automatically detects `SSH_CONNECTION` / `SSH_TTY`, avoids invisible host GUI popups, and provides a one-key `c` helper to copy ready-to-run `scp` pull commands.
- **File Notes & Bookmarks (SQLite WAL)**: Attach multi-line notes that follow files across rename/move via NTFS FileID (`GetFileInformationByHandle`), plus sidebar bookmarks and recent history.
- **Safe Windows File Operations**: Create folders, rename, multi-select (`Space`), cut/move (`x` → `p` or `m`), and send to the Windows Recycle Bin (`d` with confirmation).
- **PowerShell 7 Directory Sync**: Exit with `q` to drop right into your last browsed directory in PowerShell 7 (`Q` exits without changing directory).
- **5 Built-in Themes**: Catppuccin Mocha (default), Tokyo Night, Dracula, Nord, and Gruvbox — switchable live with `t`.

## Quick Start

### Requirements
- Go 1.22+ (no C/GCC toolchain needed; SQLite is pure Go)
- Windows 10/11 + PowerShell 7 (also works smoothly over OpenSSH / Termux)

### Build & Install for PowerShell 7

```powershell
# Build and install folio.exe + PowerShell 7 cd-on-exit integration
pwsh -File .\scripts\install-pwsh.ps1

# Reload your PowerShell profile
. $PROFILE

# Launch Folio in the current directory
folio
```

### Run Without Installing

```powershell
go run ./cmd/folio
```

## Keybindings

| Key | Action |
|---|---|
| `↑/↓` or `j/k` | Move cursor (`g`/`G` top/bottom, `PgUp`/`PgDn` half-page) |
| `J/K` or mouse wheel | Scroll preview / reader directly (no need to switch panel focus) |
| `Enter` / `→` / `l` | Enter folder / follow folder `.lnk` / open fullscreen reader |
| `←` / `h` / `Backspace` | Go to parent directory (at drive root, opens drive switcher) |
| `:` / `\` | Switch drive (`C:\`, `D:\`, ...) or jump to any path |
| `Tab` / `1` `2` `3` | Switch panel focus (in narrow terminals, `1` opens bookmark & drive overlay) |
| `/` | Live fuzzy filter (`Enter` lock, `Esc` clear) |
| `Space` | Toggle multi-select |
| `n` | Add or edit note for current item (`Ctrl+S` save) |
| `b` | Bookmark / unbookmark current directory |
| `a` / `r` | New folder / Rename |
| `x` → `p` / `m` | Mark to move & paste in target directory / Move by path |
| `d` | Move to Windows Recycle Bin (with confirmation) |
| `o` / `c` / `y` | Open with default app / Copy `scp` command / Copy full path |
| `s` / `S` / `.` | Cycle sort field / Reverse order / Toggle hidden files |
| `t` / `i` / `R` | Theme picker (live preview) / Toggle icon mode / Refresh |
| `?` | Show full keybinding cheat sheet |
| `q` / `Q` | Quit (sync directory to PowerShell / keep original directory) |

## Configuration

Stored locally in `%AppData%\folio\config.json` (or `$FOLIO_DATA_DIR/config.json`):

```json
{
  "theme": "catppuccin",
  "icon_mode": "unicode",
  "show_hidden": false,
  "sort_by": "name",
  "sort_asc": true,
  "ssh_host_alias": "",
  "sync_cwd_on_quit": true,
  "preview_max_bytes": 524288
}
```

Set `"ssh_host_alias"` to your SSH config alias so pressing `c` generates ready-to-paste `scp <alias>:"..." ./` commands.

## Architecture

```text
cmd/folio/         CLI entrypoint & --cwd-file shell hook
internal/config/   Local config persistence & SSH detection
internal/theme/    Built-in color palettes
internal/fs/       Directory listing, fuzzy filter, Win32 Recycle Bin / FileID / .lnk / clipboard
internal/preview/  Markdown, syntax highlighting, PDF/Office/archive/image previews
internal/notes/    Pure-Go SQLite WAL store for FileID notes, bookmarks, recents
internal/tui/      Bubble Tea responsive 3/2/1-column TUI, reader & modals
scripts/           PowerShell 7 installation & shell integration
```

## Testing

```powershell
go test ./...
```
