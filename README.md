# Folio

English | [简体中文](README.zh-CN.md)

A lightweight, keyboard-driven multi-pane terminal file manager written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss).

## Features

- **Responsive TUI**: Multi-pane layout (bookmarks, file list, preview) that adapts to 3, 2, or 1 column across desktop and narrow SSH/Termux terminals. Uses single-width Unicode glyphs by default (toggle Nerd Font icons with `i`).
- **Built-in Preview & Reader**: Markdown (`glamour`), syntax-highlighted code and text (`chroma`), text extraction for PDF and Office (`.docx`, `.xlsx`, `.pptx`), archive listings (`.zip`, `.tar.gz`), image metadata, and Windows `.lnk` target inspection.
- **Notes & Bookmarks**: SQLite (WAL) local storage for bookmarks, recent directories, and multi-line item notes. On Windows, notes track files across rename and move via NTFS FileID.
- **Shell & SSH Integration**: Writes the final directory on exit via `--cwd-file` so shells can `cd` into it (`q` syncs, `Q` preserves cwd). Detects `SSH_CONNECTION` / `SSH_CLIENT` / `SSH_TTY` to suppress GUI opens and generates `scp` pull commands (`c`).
- **Themes & Navigation**: Fuzzy filtering (`/`), multi-select (`Space`), mouse-wheel scrolling, and 5 switchable themes (`catppuccin`, `tokyonight`, `dracula`, `nord`, `gruvbox`).

## Platform Support

| Capability | Windows | Linux / macOS |
| --- | --- | --- |
| Browse, filter, preview, bookmarks, `--cwd-file`, SSH detection | Supported | Supported |
| File deletion (`d`) | Recycle Bin (with confirmation) | **Permanent delete** (`os.RemoveAll`) |
| Note tracking across rename/move | Supported (NTFS FileID) | Not yet implemented |
| Open with default app (`o`) / clipboard (`c`, `y`) | Supported | Not yet implemented |
| Drive switcher (`:`) / `.lnk` parsing | Supported | Root `/` only / N/A |

## Quick Start

Requires **Go 1.27.5+** (pure-Go SQLite; no CGO toolchain required).

```sh
# Build
go build -o folio ./cmd/folio

# Or run directly
go run ./cmd/folio
```

### Shell Integration

Exit-directory sync uses `--cwd-file <path>` and can be wrapped in any shell:

```powershell
# PowerShell: install binary and configure profile wrapper
pwsh -File .\scripts\install-pwsh.ps1
. $PROFILE
```

Dedicated Bash/Zsh wrapper scripts are planned. Until then, pass `--cwd-file` directly from a shell function.

### CLI Flags

```text
folio [--cwd-file <path>] [--theme <name>] [--ssh-host <alias>] [--version] [directory]
```

## Keybindings

| Key | Action |
| --- | --- |
| `j`/`k`, `↑`/`↓` | Move cursor (`g`/`G` top/bottom, `PgUp`/`PgDn` half-page) |
| `J`/`K`, mouse wheel | Scroll preview or fullscreen reader |
| `Enter`, `→`, `l` | Enter directory / open fullscreen reader |
| `←`, `h`, `Backspace` | Parent directory (opens drive picker at drive root) |
| `:` / `\` | Switch drive / jump to path |
| `Tab`, `1` `2` `3` | Switch panel focus (`1` opens overlay in narrow layout) |
| `/` | Fuzzy filter (`Enter` lock, `Esc` clear) |
| `Space` | Toggle multi-select |
| `a` / `r` / `d` | New folder / Rename / Delete (see platform support above) |
| `x` → `p` / `m` | Mark & paste move / Move to path |
| `n` / `b` | Edit note (`Ctrl+S` save) / Toggle bookmark |
| `o` / `c` / `y` | Open with default app / Copy `scp` command / Copy path |
| `s` / `S` / `.` | Sort field / Reverse order / Toggle hidden files |
| `t` / `i` / `R` | Theme picker / Toggle icons / Refresh |
| `q` / `Q` / `?` | Quit & sync cwd / Quit without sync / Full keybinding help |

## Configuration

Stored at `<UserConfigDir>/folio/config.json` (override directory via `FOLIO_DATA_DIR`):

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

Set `ssh_host_alias` to customize the `scp <alias>:"..." ./` command copied with `c`.

## Layout

```text
cmd/folio/         CLI entrypoint and --cwd-file hook
internal/config/   Config persistence and SSH session detection
internal/theme/    Color palettes
internal/fs/       Listing, filtering, .lnk parsing, and platform file ops
internal/preview/  Markdown, syntax highlighting, PDF/Office/archive/image preview
internal/notes/    SQLite WAL store for notes, bookmarks, and recents
internal/tui/      Bubble Tea UI, fullscreen reader, and modals
scripts/           Shell integration scripts
```

## Test

```sh
go test ./...
```
