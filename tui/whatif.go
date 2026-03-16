package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"batteye/model"
	"batteye/theme"
)

type WhatIfModel struct {
	theme        theme.Theme
	pred         model.Predictor
	result       *model.WhatIfResult
	selectedApps []string
	snapshot     model.DisplaySnapshot
	focused      bool
	width        int
	height       int
}

func NewWhatIfModel(th theme.Theme, pred model.Predictor) *WhatIfModel {
	return &WhatIfModel{theme: th, pred: pred}
}

func (w *WhatIfModel) Panel() Panel                           { return PanelWhatIf }
func (w *WhatIfModel) SetFocused(focused bool)                { w.focused = focused }
func (w *WhatIfModel) SetSize(width int, height int)          { w.width = width; w.height = height }
func (w *WhatIfModel) SetSnapshot(snap model.DisplaySnapshot) {
	w.snapshot = snap
	if len(w.selectedApps) > 0 {
		r := w.pred.WhatIf(snap, w.selectedApps)
		w.result = &r
	}
}

func (w *WhatIfModel) SetSelectedApps(apps []string) {
	w.selectedApps = apps
	if len(apps) == 0 {
		w.result = nil
		return
	}
	r := w.pred.WhatIf(w.snapshot, apps)
	w.result = &r
}

func (w *WhatIfModel) Update(msg tea.Msg) (PanelModel, tea.Cmd) {
	if !w.focused {
		return w, nil
	}
	if msg, ok := msg.(tea.KeyMsg); ok {
		if resolveAction(DefaultKeyMap, msg) == ActionClearWhatIf {
			w.selectedApps = nil
			w.result = nil
		}
	}
	return w, nil
}

func (w *WhatIfModel) View() string {
	pal := w.theme.Palette()
	muted := lipgloss.NewStyle().Foreground(pal[theme.ColorMuted])
	text := lipgloss.NewStyle().Foreground(lipgloss.Color("#c0caf5"))
	success := lipgloss.NewStyle().Foreground(pal[theme.ColorSuccess]).Bold(true)

	var b strings.Builder

	if w.result == nil || len(w.selectedApps) == 0 {
		b.WriteString(muted.Render("Select apps with "))
		b.WriteString(text.Bold(true).Render("Space"))
		b.WriteString(muted.Render(" to simulate"))
		b.WriteString("\n")
		b.WriteString(muted.Render("removing them from workload"))
	} else {
		// Selected apps list (truncated)
		apps := strings.Join(w.selectedApps, ", ")
		if len(apps) > w.width-8 && w.width > 12 {
			apps = apps[:w.width-12] + "…"
		}
		b.WriteString(muted.Render("removing: "))
		b.WriteString(text.Render(apps))
		b.WriteString("\n\n")

		// Current vs projected
		b.WriteString(muted.Render("  now   "))
		b.WriteString(text.Render(fmt.Sprintf("%.1fW  %s", w.snapshot.Battery.DrainWatts, formatTimeRemaining(w.snapshot.TimeRemainingMin))))
		b.WriteString("\n")

		b.WriteString(success.Render("  after "))
		b.WriteString(success.Render(fmt.Sprintf("%.1fW  %s", w.result.NewWatts, formatTimeRemaining(w.result.NewTimeRemMin))))
		b.WriteString("\n\n")

		if w.result.GainMin > 0 {
			b.WriteString(success.Render(fmt.Sprintf("  +%s gained", formatTimeRemaining(w.result.GainMin))))
		}

		b.WriteString("\n")
		b.WriteString(muted.Render("  x: clear selection"))
	}

	return panelBox(w.theme, "What-If", b.String(), w.width, w.height, w.focused)
}
