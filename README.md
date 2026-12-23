# Folio

English | [简体中文](README.zh-CN.md)

Keyboard-driven multi-pane terminal file manager written in Go.

## Install

Requires Go 1.27.5+ (pure Go, no CGO).

```sh
go install github.com/yjt0907/Folio/cmd/folio@latest
```

Or build from source:

```sh
go build -o folio ./cmd/folio
```

Prebuilt binaries for Windows, Linux, and macOS are published on [Releases](https://github.com/yjt0907/Folio/releases).

## Shell Integration

Optional wrappers sync the shell working directory on exit via `--cwd-file` (`q` syncs, `Q` preserves cwd):

```sh
# Bash / Zsh (Linux, macOS)
sh ./scripts/install-sh.sh
```

```powershell
# PowerShell (Windows)
pwsh -File .\scripts\install-pwsh.ps1
```

## Usage

```text
folio [--cwd-file <path>] [--theme <name>] [--ssh-host <alias>] [--version] [directory]
```

| Key | Action |
| --- | --- |
| `j`/`k`, `↑`/`↓` | Move cursor (`g`/`G` ends, `PgUp`/`PgDn` half-page) |
| `J`/`K`, wheel | Scroll preview or reader |
| `Enter`, `l`, `→` | Enter directory / open reader |
| `h`, `←`, `Backspace` | Parent directory |
| `:`, `\` | Jump to path / switch drive or mount |
| `Tab`, `1` `2` `3` | Switch pane (`1` opens overlay in narrow view) |
| `/` | Fuzzy filter (`Enter` lock, `Esc` clear) |
| `Space` | Multi-select |
| `a` / `r` / `d` | New folder / Rename / Move to trash |
| `x` → `p` / `m` | Cut & move / Move by path |
| `n` / `b` | Edit note / Toggle bookmark |
| `o` / `c` / `y` | Open / Copy `scp` command / Copy path |
| `s` / `S` / `.` | Sort / Reverse / Toggle hidden |
| `t` / `i` / `R` | Theme / Icons / Refresh |
| `q` / `Q` / `?` | Quit (sync cwd) / Quit (keep cwd) / Help |

## Notes

- **Config**: `<UserConfigDir>/folio/config.json` (override via `FOLIO_DATA_DIR`). Set `ssh_host_alias` to customize `c` (`scp`) output.
- **Previews**: Markdown, syntax-highlighted text/code, PDF/Office text extraction, ZIP/tar.gz listings, image metadata, and Windows `.lnk` targets.
- **Platform**: Delete moves to Recycle Bin (Windows), XDG Trash (Linux), or `~/.Trash` (macOS). Notes track rename/move via NTFS FileID (Windows) or `dev:inode` (Unix). Clipboard uses native tools with OSC 52 fallback on SSH/Unix.

## License

[MIT](LICENSE)
