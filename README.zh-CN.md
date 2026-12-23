# Folio

[English](README.md) | 简体中文

基于 Go 的键盘驱动多栏终端文件管理器。

## 安装

需要 Go 1.27.5+（纯 Go，无需 CGO）。

```sh
go install github.com/yjt0907/Folio/cmd/folio@latest
```

或从源码编译：

```sh
go build -o folio ./cmd/folio
```

Windows、Linux 与 macOS 预编译文件发布在 [Releases](https://github.com/yjt0907/Folio/releases)。

## Shell 集成

可选脚本通过 `--cwd-file` 在退出时同步 Shell 工作目录（`q` 同步，`Q` 保持原目录）：

```sh
# Bash / Zsh (Linux, macOS)
sh ./scripts/install-sh.sh
```

```powershell
# PowerShell (Windows)
pwsh -File .\scripts\install-pwsh.ps1
```

## 用法

```text
folio [--cwd-file <path>] [--theme <name>] [--ssh-host <alias>] [--version] [directory]
```

| 按键 | 功能 |
| --- | --- |
| `j`/`k`、`↑`/`↓` | 移动光标（`g`/`G` 首尾，`PgUp`/`PgDn` 半页） |
| `J`/`K`、滚轮 | 滚动预览或阅读器 |
| `Enter`、`l`、`→` | 进入目录 / 打开阅读器 |
| `h`、`←`、`Backspace` | 返回上级目录 |
| `:`、`\` | 跳转路径 / 切换磁盘或挂载 |
| `Tab`、`1` `2` `3` | 切换面板（窄屏下 `1` 打开浮层） |
| `/` | 模糊筛选（`Enter` 锁定，`Esc` 清除） |
| `Space` | 多选 |
| `a` / `r` / `d` | 新建目录 / 重命名 / 移入回收站 |
| `x` → `p` / `m` | 剪切移动 / 按路径移动 |
| `n` / `b` | 编辑备注 / 切换书签 |
| `o` / `c` / `y` | 打开 / 复制 `scp` 命令 / 复制路径 |
| `s` / `S` / `.` | 排序 / 反转 / 显隐隐藏文件 |
| `t` / `i` / `R` | 主题 / 图标 / 刷新 |
| `q` / `Q` / `?` | 退出并同步目录 / 退出不同步 / 帮助 |

## 说明

- **配置**：`<UserConfigDir>/folio/config.json`（可用 `FOLIO_DATA_DIR` 覆盖）。配置 `ssh_host_alias` 可自定义 `c`（`scp`）命令。
- **预览**：Markdown、代码与文本高亮、PDF/Office 文本提取、ZIP/tar.gz 清单、图片元信息及 Windows `.lnk` 目标。
- **平台行为**：删除会移入回收站（Windows）、XDG Trash（Linux）或 `~/.Trash`（macOS）。备注通过 NTFS FileID（Windows）或 `dev:inode`（Unix）跟随重命名与移动。剪贴板优先调用系统工具，SSH/Unix 无工具时回退 OSC 52。

## 开源协议

[MIT](LICENSE)
