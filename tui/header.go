package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"batteye/model"
	"batteye/theme"
)

type HeaderModel struct {
	theme   theme.Theme
	snap    model.DisplaySnapshot
	focused bool
	width   int
	height  int
}

func NewHeaderModel(th theme.Theme) *HeaderModel {
	return &HeaderModel{theme: th}
}

func (h *HeaderModel) Panel() Panel                              { return PanelHeader }
func (h *HeaderModel) SetFocused(focused bool)                   { h.focused = focused }
func (h *HeaderModel) SetSize(width int, height int)             { h.width = width; h.height = height }
func (h *HeaderModel) SetSnapshot(snap model.DisplaySnapshot)    { h.snap = snap }
func (h *HeaderModel) Update(msg tea.Msg) (PanelModel, tea.Cmd) { return h, nil }

func (h *HeaderModel) View() string {
	bat := h.snap.Battery
	pwr := h.snap.Power
	pal := h.theme.Palette()
	muted := lipgloss.NewStyle().Foreground(pal[theme.ColorMuted])
	text := lipgloss.NewStyle().Foreground(lipgloss.Color("#c0caf5"))
	bold := text.Bold(true)

	// Loading state
	if bat.CurrentPct == 0 && pwr.PackageW == 0 && bat.CycleCount == 0 {
		content := muted.Render("  Collecting first sample...")
		return panelBox(h.theme, "⚡ batteye", content, h.width, h.height, false)
	}

	// Battery bar with color coding
	barColor := pal[theme.ColorSuccess]
	if bat.CurrentPct < 20 {
		barColor = pal[theme.ColorDanger]
	} else if bat.CurrentPct < 50 {
		barColor = pal[theme.ColorWarning]
	}
	barStyle := lipgloss.NewStyle().Foreground(barColor)
	emptyStyle := lipgloss.NewStyle().Foreground(pal[theme.ColorMuted])

	const barW = 20
	filled := bat.CurrentPct * barW / 100
	if filled > barW {
		filled = barW
	}
	bar := barStyle.Render(strings.Repeat("█", filled)) +
		emptyStyle.Render(strings.Repeat("░", barW-filled))
	pctStr := barStyle.Bold(true).Render(fmt.Sprintf(" %d%%", bat.CurrentPct))

	// Time remaining
	timeStr := formatTimeRemaining(bat.TimeRemMin)

	// Status line
	status := "⏚ Discharging"
	statusStyle := text
	if bat.IsCharging {
		status = "⚡ Charging"
		statusStyle = lipgloss.NewStyle().Foreground(pal[theme.ColorSuccess])
	}

	// Build content
	line1 := fmt.Sprintf(" %s%s  %s  %s",
		bar, pctStr,
		bold.Render(timeStr),
		statusStyle.Render(status),
	)

	drainLabel := muted.Render("drain ")
	cpuLabel := muted.Render("cpu ")
	gpuLabel := muted.Render("gpu ")
	healthLabel := muted.Render("health ")
	cycleLabel := muted.Render("cycles ")

	// Color drain by severity
	drainColor := pal[theme.ColorSuccess]
	if bat.DrainWatts > 15 {
		drainColor = pal[theme.ColorDanger]
	} else if bat.DrainWatts > 8 {
		drainColor = pal[theme.ColorWarning]
	}
	drainVal := lipgloss.NewStyle().Foreground(drainColor).Bold(true)

	line2 := fmt.Sprintf(" %s%s  %s%s  %s%s  %s%s  %s%s",
		drainLabel, drainVal.Render(fmt.Sprintf("%.1fW", bat.DrainWatts)),
		cpuLabel, text.Render(fmt.Sprintf("%.1fW", pwr.CPUW)),
		gpuLabel, text.Render(fmt.Sprintf("%.1fW", pwr.GPUW)),
		healthLabel, text.Render(fmt.Sprintf("%d%%", bat.HealthPct)),
		cycleLabel, text.Render(fmt.Sprintf("%d", bat.CycleCount)),
	)

	content := lipgloss.JoinVertical(lipgloss.Left, line1, line2)
	return panelBox(h.theme, "⚡ batteye", content, h.width, h.height, false)
}

func formatTimeRemaining(minutes float64) string {
	if minutes <= 0 {
		return "--:--"
	}
	h := int(minutes) / 60
	m := int(minutes) % 60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}
