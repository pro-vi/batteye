package tui

import (
	"github.com/charmbracelet/lipgloss"

	"batteye/theme"
)

// bordered returns a style that enforces exact width AND height.
func bordered(th theme.Theme, width, height int, focused bool) lipgloss.Style {
	borderColor := th.Palette()[theme.ColorMuted]
	if focused {
		borderColor = th.Palette()[theme.ColorPrimary]
	}
	s := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderColor)
	if width > 0 {
		s = s.Width(width - 2)
	}
	if height > 0 {
		s = s.Height(height - 2)
	}
	return s
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}
