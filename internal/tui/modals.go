package tui

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/yjt0907/Folio/internal/theme"
)

type modalKind int

const (
	modalNone modalKind = iota
	modalMkdir
	modalRename
	modalNote
	modalDeleteConfirm
	modalMoveDest
	modalTheme
	modalBookmarksOverlay
	modalGoTo
	modalHelp
	modalSSHOpenConfirm
)

func (m *Model) renderModalOverlay(base string) string {
	var title, content, footer string
	boxW := min(m.width-4, 62)
	if boxW < 34 {
		boxW = max(m.width-2, 24)
	}
	innerW := boxW - 4

	keySt := lipgloss.NewStyle().Foreground(m.theme.Accent).Bold(true)
	subSt := lipgloss.NewStyle().Foreground(m.theme.Subtle)
	warnSt := lipgloss.NewStyle().Foreground(m.theme.Danger).Bold(true)
	mutSt := lipgloss.NewStyle().Foreground(m.theme.Muted)

	switch m.modal {
	case modalMkdir:
		title = "新建文件夹"
		content = subSt.Render("名称:") + "\n" + m.textInput.View()
		footer = keySt.Render("Enter") + subSt.Render(" 创建  ") + keySt.Render("Esc") + subSt.Render(" 取消")

	case modalRename:
		title = "重命名"
		content = subSt.Render("新名称:") + "\n" + m.textInput.View()
		footer = keySt.Render("Enter") + subSt.Render(" 确认  ") + keySt.Render("Esc") + subSt.Render(" 取消")

	case modalNote:
		title = "编辑备注 — " + truncatePlain(m.modalTargetName, innerW-12)
		content = m.noteArea.View()
		footer = keySt.Render("Ctrl+S") + subSt.Render(" 保存（清空即删除）  ") + keySt.Render("Esc") + subSt.Render(" 取消")

	case modalDeleteConfirm:
		title = "移入回收站确认"
		var b strings.Builder
		b.WriteString(warnSt.Render(fmt.Sprintf("确认将以下 %d 项移入回收站？", len(m.modalDeletePaths))))
		b.WriteString("\n\n")
		for i, p := range m.modalDeletePaths {
			if i >= 6 {
				b.WriteString(mutSt.Render(fmt.Sprintf("... 另有 %d 项", len(m.modalDeletePaths)-6)))
				break
			}
			b.WriteString("  • " + truncatePathMiddle(p, innerW-4) + "\n")
		}
		b.WriteString("\n" + mutSt.Render("注：.lnk 快捷方式仅删除自身，不影响目标程序。"))
		content = strings.TrimRight(b.String(), "\n")
		footer = keySt.Render("y / Enter") + subSt.Render(" 确认移入回收站  ") + keySt.Render("n / Esc") + subSt.Render(" 取消")

	case modalMoveDest:
		title = fmt.Sprintf("移动 %d 项到目标目录", len(m.modalMovePaths))
		var b strings.Builder
		b.WriteString(subSt.Render("输入目标路径（留空则仅用 x/p 剪切粘贴）：") + "\n")
		b.WriteString(m.textInput.View() + "\n")
		if len(m.bookmarks) > 0 {
			b.WriteString("\n" + mutSt.Render("提示：也可以按 Esc 后先 x 剪切，再切到书签按 p 移动。"))
		}
		content = b.String()
		footer = keySt.Render("Enter") + subSt.Render(" 移动  ") + keySt.Render("Esc") + subSt.Render(" 取消")

	case modalTheme:
		title = "配色主题（上下实时预览）"
		themes := theme.All()
		var rows []string
		for i, t := range themes {
			cursor := "  "
			nameStyle := lipgloss.NewStyle().Foreground(m.theme.Text)
			if i == m.themeCursor {
				cursor = lipgloss.NewStyle().Foreground(m.theme.Accent).Bold(true).Render("▌ ")
				nameStyle = lipgloss.NewStyle().Foreground(m.theme.SelectionFg).Background(m.theme.SelectionBg).Bold(true)
			}
			swatch := lipgloss.NewStyle().Foreground(t.Accent).Render("●") +
				lipgloss.NewStyle().Foreground(t.Secondary).Render("●") +
				lipgloss.NewStyle().Foreground(t.Executable).Render("●") +
				lipgloss.NewStyle().Foreground(t.Warning).Render("●")
			line := cursor + swatch + " " + nameStyle.Render(fmt.Sprintf("%-12s", t.DisplayName)) + " " + mutSt.Render(truncatePlain(t.Description, innerW-24))
			rows = append(rows, line)
		}
		content = strings.Join(rows, "\n")
		footer = keySt.Render("j/k") + subSt.Render(" 预览  ") + keySt.Render("Enter") + subSt.Render(" 应用并保存  ") + keySt.Render("Esc") + subSt.Render(" 还原")

	case modalBookmarksOverlay:
		title = "书签、挂载与最近访问"
		if runtime.GOOS == "windows" {
			title = "书签、磁盘与最近访问"
		}
		content = m.renderSidebarBody(innerW, min(m.height-10, 18))
		footer = keySt.Render("j/k") + subSt.Render(" 选择  ") + keySt.Render("Enter") + subSt.Render(" 跳转  ") + keySt.Render("d") + subSt.Render(" 取消收藏  ") + keySt.Render("Esc") + subSt.Render(" 关闭")

	case modalGoTo:
		isWin := runtime.GOOS == "windows"
		title = "切换挂载 / 跳转目录"
		prompt := "输入路径（支持 ~），留空则跳转下方选中位置："
		listLabel := "根目录与挂载："
		if isWin {
			title = "切换磁盘 / 跳转目录"
			prompt = "输入路径或盘符（如 d 或 D:\\work），留空则跳转下方选中磁盘："
			listLabel = "本地磁盘："
		}
		var b strings.Builder
		b.WriteString(subSt.Render(prompt) + "\n")
		b.WriteString(m.textInput.View() + "\n\n")
		b.WriteString(mutSt.Render(listLabel) + "\n")
		if len(m.drives) == 0 {
			b.WriteString(mutSt.Render("  (未检测到可用根目录)"))
		} else {
			bestIdx := currentMountIndex(m.cwd, m.drives, isWin)
			for i, drv := range m.drives {
				cursor := "  "
				labelSt := lipgloss.NewStyle().Foreground(m.theme.Text)
				if i == m.driveCursor {
					cursor = lipgloss.NewStyle().Foreground(m.theme.Accent).Bold(true).Render("▌ ")
					labelSt = lipgloss.NewStyle().Foreground(m.theme.SelectionFg).Background(m.theme.SelectionBg).Bold(true)
				}
				tag := ""
				if i == bestIdx {
					tag = " " + mutSt.Render("(当前)")
				}
				b.WriteString(cursor + labelSt.Render(" "+drv+" ") + tag + "\n")
			}
		}
		content = strings.TrimRight(b.String(), "\n")
		footer = keySt.Render("↑↓") + subSt.Render(" 选择  ") + keySt.Render("Enter") + subSt.Render(" 跳转  ") + keySt.Render("Esc") + subSt.Render(" 取消")

	case modalSSHOpenConfirm:
		title = "SSH 远程会话提示"
		scpCmd := m.currentSCPCommand()
		content = subSt.Render("检测到当前运行在 SSH 终端中，调用宿主机默认程序会打开桌面窗口。") + "\n\n" +
			mutSt.Render("推荐用 scp 拉取到本地查看：") + "\n" +
			lipgloss.NewStyle().Foreground(m.theme.Secondary).Render(truncatePlain(scpCmd, innerW))
		footer = keySt.Render("c") + subSt.Render(" 复制 scp 命令  ") + keySt.Render("o") + subSt.Render(" 仍在宿主机打开  ") + keySt.Render("Esc") + subSt.Render(" 取消")

	case modalHelp:
		boxW = min(m.width-4, 68)
		innerW = boxW - 4
		title = "Folio 快捷键速查"
		pairs := [][2]string{
			{"↑↓ / j k", "上下移动光标；g / G 跳转首尾"},
			{"J / K / 滚轮", "直接上下滚动预览面板（鼠标在预览/阅读区滑动）"},
			{"→ / l / Enter", "进入文件夹，或全屏阅读文档/代码/PDF/压缩包"},
			{"← / h / Backspace", "返回上一级目录（根目录再按一次打开跳转）"},
			{": / \\", "切换磁盘/挂载点或输入任意路径直达"},
			{"Tab / 1 2 3", "在 书签 / 文件 / 预览 面板间切换焦点"},
			{"/", "实时模糊筛选当前目录（Enter 锁定，Esc 清空）"},
			{"Space", "多选标记文件（配合 x/p 移动 或 d 移入回收站）"},
			{"n", "添加 / 编辑当前项备注（SQLite + FileID 跟随）"},
			{"b", "收藏 / 取消收藏当前目录到书签"},
			{"a / r", "新建文件夹 / 重命名当前项"},
			{"x → p / m", "剪切并在目标目录按 p 移动；或 m 输入路径移动"},
			{"d", "移入回收站（带二次确认）"},
			{"o / c / y", "默认程序打开 / 复制 scp 命令 / 复制完整路径"},
			{"s / S / .", "切换排序字段 / 升降序 / 显隐隐藏文件"},
			{"t / i / R", "切换配色主题 / 切换图标风格 / 刷新目录"},
			{"q / Q", "退出（q 同步目录给 Shell；Q 保持原目录）"},
		}
		var rows []string
		for _, p := range pairs {
			rows = append(rows, keySt.Render(fmt.Sprintf("%-18s", p[0]))+subSt.Render(truncatePlain(p[1], innerW-18)))
		}
		content = strings.Join(rows, "\n")
		footer = keySt.Render("? / Esc") + subSt.Render(" 关闭帮助")
	}

	body := content + "\n\n" + footer
	maxBodyLines := max(m.height-6, 4)
	bodyLines := strings.Split(body, "\n")
	if len(bodyLines) > maxBodyLines {
		contentLines := strings.Split(content, "\n")
		keep := max(maxBodyLines-3, 1)
		if len(contentLines) > keep {
			content = strings.Join(contentLines[:keep], "\n") + "\n" + mutSt.Render("... (调大窗口查看完整内容)")
		}
		body = content + "\n\n" + footer
	}

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.theme.Accent).
		Background(m.theme.Surface).
		Padding(0, 1).
		Width(boxW - 2).
		Render(
			lipgloss.NewStyle().Foreground(m.theme.Accent).Bold(true).Render(title) +
				"\n" +
				lipgloss.NewStyle().Foreground(m.theme.BorderInactive).Render(strings.Repeat("─", max(innerW-2, 10))) +
				"\n" +
				body,
		)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box,
		lipgloss.WithWhitespaceChars(" "),
	)
}
