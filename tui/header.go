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

func NewHeaderModel(th theme.Theme) *HeaderModel  { return &HeaderModel{theme: th} }
func (h *HeaderModel) Panel() Panel                { return PanelHeader }
func (h *HeaderModel) SetFocused(focused bool)     { h.focused = focused }
func (h *HeaderModel) SetSize(w, ht int)           { h.width = w; h.height = ht }
func (h *HeaderModel) SetSnapshot(s model.DisplaySnapshot) { h.snap = s }
func (h *HeaderModel) Update(msg tea.Msg) (PanelModel, tea.Cmd) { return h, nil }

func (h *HeaderModel) View() string {
	bat := h.snap.Battery
	pwr := h.snap.Power
	pal := h.theme.Palette()
	muted := lipgloss.NewStyle().Foreground(pal[theme.ColorMuted])
	text := lipgloss.NewStyle().Foreground(lipgloss.Color("#c0caf5"))

	title := lipgloss.NewStyle().Bold(true).Foreground(pal[theme.ColorPrimary]).Render("⚡ batteye")

	// Loading state — always render 2 content lines for consistent height
	if bat.CurrentPct == 0 && pwr.PackageW == 0 && bat.CycleCount == 0 {
		line1 := title + "  " + muted.Render("collecting...")
		line2 := muted.Render(" ")
		content := lipgloss.JoinVertical(lipgloss.Left, line1, line2)
		return bordered(h.theme, h.width, h.height, false).Render(content)
	}

	// Battery bar
	barColor := pal[theme.ColorSuccess]
	if bat.CurrentPct < 20 {
		barColor = pal[theme.ColorDanger]
	} else if bat.CurrentPct < 50 {
		barColor = pal[theme.ColorWarning]
	}
	filled := bat.CurrentPct * 15 / 100
	if filled > 15 { filled = 15 }
	bar := lipgloss.NewStyle().Foreground(barColor).Render(strings.Repeat("█", filled)) +
		muted.Render(strings.Repeat("░", 15-filled))
	pctStr := lipgloss.NewStyle().Foreground(barColor).Bold(true).Render(fmt.Sprintf("%d%%", bat.CurrentPct))

	status := muted.Render("discharging")
	if bat.IsCharging {
		status = lipgloss.NewStyle().Foreground(pal[theme.ColorSuccess]).Render("charging")
	}

	drainColor := pal[theme.ColorSuccess]
	if bat.DrainWatts > 15 {
		drainColor = pal[theme.ColorDanger]
	} else if bat.DrainWatts > 8 {
		drainColor = pal[theme.ColorWarning]
	}

	line1 := fmt.Sprintf("%s  %s %s  %s  %s",
		title, bar, pctStr,
		text.Bold(true).Render(formatTimeRemaining(bat.TimeRemMin)),
		status)

	line2 := fmt.Sprintf("%s %s  %s %s  %s %s  %s %s  %s %s",
		muted.Render("drain"), lipgloss.NewStyle().Foreground(drainColor).Bold(true).Render(fmt.Sprintf("%.1fW", bat.DrainWatts)),
		muted.Render("cpu"), text.Render(fmt.Sprintf("%.1fW", pwr.CPUW)),
		muted.Render("gpu"), text.Render(fmt.Sprintf("%.1fW", pwr.GPUW)),
		muted.Render("health"), text.Render(fmt.Sprintf("%d%%", bat.HealthPct)),
		muted.Render("cycles"), text.Render(fmt.Sprintf("%d", bat.CycleCount)))

	content := lipgloss.JoinVertical(lipgloss.Left, line1, line2)
	return bordered(h.theme, h.width, h.height, false).Render(content)
}

func formatTimeRemaining(minutes float64) string {
	if minutes <= 0 {
		return "--:--"
	}
	h := int(minutes) / 60
	m := int(minutes) % 60
	if h > 0 {
		return fmt.Sprintf("%dh%02dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}
