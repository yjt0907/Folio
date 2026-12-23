# Folio

[English](README.md) | 简体中文

基于 Go（[Bubble Tea](https://github.com/charmbracelet/bubbletea) + [Lip Gloss](https://github.com/charmbracelet/lipgloss)）的轻量级、键盘驱动多栏终端文件管理器。

## 核心特性

- **响应式多栏界面**：包含书签、文件列表、预览三栏，根据终端宽度在 3 / 2 / 1 栏间自动切换，适配桌面与 Termux/SSH 窄屏。默认使用单宽 Unicode 符号，按 `i` 可切换 Nerd Font 图标。
- **内置预览与全屏阅读**：支持 Markdown 渲染（`glamour`）、代码与文本高亮（`chroma`）、PDF 与 Office（`.docx`、`.xlsx`、`.pptx`）文本提取、压缩包（`.zip`、`.tar.gz`）目录查看、图片元信息及 Windows `.lnk` 目标解析。
- **备注与书签**：使用纯 Go SQLite（WAL）本地存储书签、最近访问和多行文件备注；Windows 下基于 NTFS FileID 在重命名/移动后保持备注关联。
- **Shell 与 SSH 集成**：通过 `--cwd-file` 在退出时写入最后所在目录，供外层 Shell 切换目录（`q` 同步，`Q` 保持原目录）；自动检测 `SSH_CONNECTION` / `SSH_CLIENT` / `SSH_TTY`，抑制远端弹窗并提供 `scp` 命令复制（`c`）。
- **主题与检索**：支持实时模糊筛选（`/`）、多选（`Space`）、鼠标滚轮滚动及 5 套内置配色主题（`catppuccin`、`tokyonight`、`dracula`、`nord`、`gruvbox`）。

## 平台支持现状

| 能力 | Windows | Linux / macOS |
| --- | --- | --- |
| 浏览、筛选、预览、书签、`--cwd-file`、SSH 检测 | 支持 | 支持 |
| 删除文件（`d`） | 移入回收站（需确认） | **直接永久删除**（`os.RemoveAll`） |
| 重命名/移动后备注跟随 | 支持（NTFS FileID） | 待实现 |
| 默认程序打开（`o`）/ 剪贴板（`c`、`y`） | 支持 | 待实现 |
| 切盘（`:`）/ `.lnk` 解析 | 支持 | 仅返回 `/` / 不适用 |

## 快速开始

需要 **Go 1.27.5+**（纯 Go SQLite，无需 CGO 工具链）。

```sh
# 编译
go build -o folio ./cmd/folio

# 或直接运行
go run ./cmd/folio
```

### Shell 目录联动

退出目录同步通过 `--cwd-file <path>` 实现，可在任意 Shell 中封装函数：

```powershell
# PowerShell：编译安装并配置 Profile 函数
pwsh -File .\scripts\install-pwsh.ps1
. $PROFILE
```

Bash/Zsh 专用安装脚本计划后续补充，目前可直接通过 Shell 函数调用 `--cwd-file`。

### 命令行参数

```text
folio [--cwd-file <path>] [--theme <name>] [--ssh-host <alias>] [--version] [directory]
```

## 常用快捷键

| 快捷键 | 功能 |
| --- | --- |
| `j`/`k`、`↑`/`↓` | 移动光标（`g`/`G` 首尾，`PgUp`/`PgDn` 半页） |
| `J`/`K`、鼠标滚轮 | 滚动预览或全屏阅读器 |
| `Enter`、`→`、`l` | 进入目录 / 打开全屏阅读器 |
| `←`、`h`、`Backspace` | 返回上级目录（盘符根目录打开切盘） |
| `:` / `\` | 切换磁盘 / 按路径跳转 |
| `Tab`、`1` `2` `3` | 切换面板焦点（窄屏下 `1` 打开浮层） |
| `/` | 模糊筛选（`Enter` 锁定，`Esc` 清除） |
| `Space` | 多选 |
| `a` / `r` / `d` | 新建文件夹 / 重命名 / 删除（见上方平台支持表） |
| `x` → `p` / `m` | 标记并粘贴移动 / 按路径移动 |
| `n` / `b` | 编辑备注（`Ctrl+S` 保存）/ 收藏目录 |
| `o` / `c` / `y` | 默认程序打开 / 复制 `scp` 命令 / 复制路径 |
| `s` / `S` / `.` | 切换排序 / 反转顺序 / 显隐隐藏文件 |
| `t` / `i` / `R` | 主题切换 / 图标模式切换 / 刷新 |
| `q` / `Q` / `?` | 退出并同步目录 / 退出不同步 / 完整快捷键表 |

## 配置

配置文件位于 `<UserConfigDir>/folio/config.json`（可通过 `FOLIO_DATA_DIR` 覆盖数据目录）：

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

设置 `ssh_host_alias` 后，按 `c` 会生成 `scp <alias>:"..." ./`。

## 目录结构

```text
cmd/folio/         CLI 入口与 --cwd-file 目录联动
internal/config/   配置读写与 SSH 会话检测
internal/theme/    配色主题
internal/fs/       目录列表、筛选、.lnk 解析与平台文件操作
internal/preview/  Markdown、代码高亮、PDF/Office/压缩包/图片预览
internal/notes/    SQLite WAL 存储（备注、书签、最近访问）
internal/tui/      Bubble Tea 界面、全屏阅读器与弹窗
scripts/           Shell 集成脚本
```

## 测试

```sh
go test ./...
```
