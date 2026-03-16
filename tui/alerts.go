package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"batteye/collector"
	"batteye/model"
	"batteye/theme"
)

type AlertsModel struct {
	theme      theme.Theme
	assertions []collector.SleepAssertion
	warnings   []string
	scroll     int
	focused    bool
	width      int
	height     int
}

func NewAlertsModel(th theme.Theme) *AlertsModel {
	return &AlertsModel{theme: th}
}

func (a *AlertsModel) Panel() Panel                           { return PanelAlerts }
func (a *AlertsModel) SetFocused(focused bool)                { a.focused = focused }
func (a *AlertsModel) SetSize(width int, height int)          { a.width = width; a.height = height }
func (a *AlertsModel) SetSnapshot(snap model.DisplaySnapshot) {
	a.warnings = nil
	if snap.Battery.CurrentPct > 0 && snap.Battery.CurrentPct < 20 {
		a.warnings = append(a.warnings, fmt.Sprintf("Battery low: %d%%", snap.Battery.CurrentPct))
	}
	if snap.Battery.HealthPct > 0 && snap.Battery.HealthPct < 80 {
		a.warnings = append(a.warnings, fmt.Sprintf("Health degraded: %d%%", snap.Battery.HealthPct))
	}
}

func (a *AlertsModel) SetAlerts(assertions []collector.SleepAssertion, warnings []string) {
	a.assertions = assertions
	a.warnings = append(a.warnings, warnings...)
}

func (a *AlertsModel) Update(msg tea.Msg) (PanelModel, tea.Cmd) {
	switch msg := msg.(type) {
	case AlertsUpdatedMsg:
		a.assertions = msg.Assertions
		a.warnings = msg.Warnings
		return a, nil
	case tea.KeyMsg:
		if !a.focused {
			return a, nil
		}
		action := resolveAction(DefaultKeyMap, msg)
		switch action {
		case ActionDown:
			a.scroll++
		case ActionUp:
			if a.scroll > 0 {
				a.scroll--
			}
		}
	}
	return a, nil
}

func (a *AlertsModel) View() string {
	pal := a.theme.Palette()
	muted := lipgloss.NewStyle().Foreground(pal[theme.ColorMuted])
	warn := lipgloss.NewStyle().Foreground(pal[theme.ColorWarning])
	danger := lipgloss.NewStyle().Foreground(pal[theme.ColorDanger])

	lines := a.buildLines()

	var b strings.Builder
	if len(lines) == 0 {
		b.WriteString(muted.Render("  No alerts"))
	} else {
		maxLines := a.height - 3
		if maxLines < 1 {
			maxLines = 1
		}
		start := a.scroll
		if start+maxLines > len(lines) {
			start = len(lines) - maxLines
			if start < 0 {
				start = 0
			}
		}
		end := start + maxLines
		if end > len(lines) {
			end = len(lines)
		}
		a.scroll = start

		for _, line := range lines[start:end] {
			if strings.Contains(line, "low") || strings.Contains(line, "degraded") {
				b.WriteString(danger.Render(line))
			} else {
				b.WriteString(warn.Render(line))
			}
			b.WriteString("\n")
		}
	}

	return panelBox(a.theme, "Alerts", b.String(), a.width, a.height, a.focused)
}

func (a *AlertsModel) buildLines() []string {
	var lines []string
	for _, w := range a.warnings {
		lines = append(lines, " ⚠ "+w)
	}
	for _, sa := range a.assertions {
		if sa.Age > 5*60*1e9 {
			lines = append(lines, fmt.Sprintf(" ⚠ %s: %s (%s)",
				sa.Name, sa.Type, sa.Age.Truncate(1e9)))
		}
	}
	return lines
}
