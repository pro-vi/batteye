package tui

import (
	"github.com/charmbracelet/lipgloss"

	"batteye/theme"
)

// panelBox wraps content in a bordered box with a title as the first line.
func panelBox(th theme.Theme, title string, content string, width, height int, focused bool) string {
	borderColor := th.Palette()[theme.ColorMuted]
	if focused {
		borderColor = th.Palette()[theme.ColorPrimary]
	}

	titleLine := ""
	if title != "" {
		titleStyle := lipgloss.NewStyle().
			Bold(true).
			Foreground(th.Palette()[theme.ColorPrimary])
		titleLine = titleStyle.Render(title) + "\n"
	}

	innerContent := titleLine + content

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderColor).
		Padding(0, 1)

	if width > 0 {
		box = box.Width(width - 2)
	}
	if height > 0 {
		box = box.Height(height - 2)
	}

	return box.Render(innerContent)
}
