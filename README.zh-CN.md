# Folio

[English](README.md) | 简体中文

面向 Windows PowerShell 7 与远程 SSH 会话的轻量级、**lazygit 风格**终端文件工作台。

基于 Go + [Bubble Tea](https://github.com/charmbracelet/bubbletea) + [Lip Gloss](https://github.com/charmbracelet/lipgloss) 构建，毫秒级启动，可自适应电脑宽屏、平板分屏与手机 Termux SSH 窄屏，将日常 Windows 文件浏览、预览、备注与整理变为顺手的单键操作。

> 本项目基于 **Gemini Helium XHigh** 开发。

## 核心特性

- **lazygit 风格多面板界面**：标题嵌入圆角边框（`[1] 书签`、`[2] 文件列表`、`[3] 预览`），聚焦状态一目了然，透明背景自然融入终端主题，并支持 3 / 2 / 1 栏响应式布局。
- **零错位排版**：默认使用纯单宽 Unicode 几何符号（按 `i` 可切换 Nerd Font 模式），避免 Windows Terminal 与 Termux 中因 CJK 或 Emoji 宽字符导致边框错位。
- **智能预览与全屏阅读器**：
  - **Markdown (`.md`)**：基于 `glamour` 的终端原生渲染；进入全屏阅读时自动按全屏宽度重新排版
  - **代码与纯文本 (`.txt` / `.log` 等)**：基于 `chroma` 的语法高亮与按视口宽度的 ANSI/宽字符软换行，纯文本在 `preview_max_bytes` 限制内完整显示
  - **PDF (`.pdf`) 与 Office (`.docx`、`.xlsx`、`.pptx`)**：纯 Go 文本提取，终端内可直接速览阅读
  - **压缩包 (`.zip`、`.tar.gz`)**：无需解压即可查看内部条目列表
  - **Windows 快捷方式 (`.lnk`)**：纯 Go 二进制解析真实目标与断链状态；移动/重命名仅作用于 `.lnk` 本身
  - **图片**：显示尺寸与格式等元信息
- **顺手滚动与鼠标支持**：启用终端鼠标/触控滚轮事件，在预览栏与全屏阅读器可直接滑动或按 `J`/`K` 滚动，并实时显示滚动百分比（按住 `Shift` 可正常拖选复制文本）。
- **SSH 场景感知**：自动检测 `SSH_CONNECTION` / `SSH_TTY`，避免在远端宿主机误弹桌面窗口，并提供 `c` 一键复制可直接执行的 `scp` 拉取命令。
- **文件备注与书签（SQLite WAL）**：支持多行备注，并基于 NTFS FileID（`GetFileInformationByHandle`）在重命名/移动后自动跟随；侧栏集成收藏书签、本地磁盘与最近访问。
- **安全的 Windows 文件操作**：支持新建文件夹、重命名、空格多选、跨盘切换、剪切移动（`x` → `p` 或 `m`）以及带二次确认的移入回收站（`d`）。
- **PowerShell 7 目录联动**：按 `q` 退出时自动将外层 PowerShell 切换至最后浏览的目录（按 `Q` 退出则保持原目录）。
- **5 套内置配色主题**：默认 Catppuccin Mocha，另含 Tokyo Night、Dracula、Nord、Gruvbox，按 `t` 可实时预览切换。

## 快速开始

### 环境要求

- Go 1.22+（纯 Go SQLite，无需安装 C/GCC 工具链）
- Windows 10/11 + PowerShell 7（兼容 OpenSSH / Termux 远程连接）

### 编译并安装到 PowerShell 7

```powershell
# 编译安装 folio.exe 并配置 PowerShell 7 退出联动目录函数
pwsh -File .\scripts\install-pwsh.ps1

# 重新加载 Profile
. $PROFILE

# 在当前目录启动 Folio
folio
```

### 不安装直接运行

```powershell
go run ./cmd/folio
```

## 快捷键说明

| 快捷键 | 功能 |
|---|---|
| `↑/↓` 或 `j/k` | 移动光标（`g`/`G` 跳转首尾，`PgUp`/`PgDn` 半页滚动） |
| `J/K` 或鼠标滚轮 | 直接上下滚动预览或阅读器（无需先切换面板焦点） |
| `Enter` / `→` / `l` | 进入文件夹 / 跟随文件夹 `.lnk` / 打开全屏阅读器 |
| `←` / `h` / `Backspace` | 返回上级目录（在盘符根目录再按一次打开切盘弹窗） |
| `:` / `\` | 切换磁盘（`C:\`、`D:\` 等）或输入任意路径直达 |
| `Tab` / `1` `2` `3` | 切换面板焦点（窄屏下 `1` 打开书签与磁盘浮层） |
| `/` | 实时模糊筛选（`Enter` 锁定，`Esc` 清除） |
| `Space` | 切换多选标记 |
| `n` | 添加或编辑当前项备注（`Ctrl+S` 保存，清空即删除） |
| `b` | 收藏 / 取消收藏当前目录 |
| `a` / `r` | 新建文件夹 / 重命名 |
| `x` → `p` / `m` | 标记移动并在目标目录粘贴 / 按路径移动 |
| `d` | 移入 Windows 回收站（带二次确认） |
| `o` / `c` / `y` | 默认程序打开 / 复制 `scp` 命令 / 复制完整路径 |
| `s` / `S` / `.` | 切换排序字段 / 反转升降序 / 显隐隐藏文件 |
| `t` / `i` / `R` | 主题实时预览切换 / 切换图标模式 / 刷新目录 |
| `?` | 打开完整快捷键速查表 |
| `q` / `Q` | 退出（同步目录到 PowerShell / 保持原目录） |

## 配置说明

配置文件位于 `%AppData%\folio\config.json`（可通过环境变量 `$FOLIO_DATA_DIR` 自定义数据目录）：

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

填写 `"ssh_host_alias"` 后，按 `c` 可一键生成 `scp <alias>:"..." ./` 拉取命令。

## 目录结构

```text
cmd/folio/         CLI 入口与 --cwd-file 终端目录联动参数
internal/config/   本地配置持久化与 SSH 会话检测
internal/theme/    内置多套终端配色主题
internal/fs/       目录枚举、模糊筛选、Win32 回收站 / FileID / .lnk / 剪贴板 / 磁盘列表
internal/preview/  Markdown 渲染、代码高亮、PDF/Office/压缩包/图片预览
internal/notes/    纯 Go SQLite WAL 存储（FileID 备注、书签、最近访问）
internal/tui/      Bubble Tea 3/2/1 栏响应式界面、阅读器、鼠标与弹窗交互
scripts/           PowerShell 7 编译安装与 Profile 集成脚本
```

## 测试

```powershell
go test ./...
```
