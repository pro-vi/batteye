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

func (w *WhatIfModel) Panel() Panel            { return PanelWhatIf }
func (w *WhatIfModel) SetFocused(focused bool)  { w.focused = focused }
func (w *WhatIfModel) SetSize(width, height int) { w.width = width; w.height = height }
func (w *WhatIfModel) SetSnapshot(snap model.DisplaySnapshot) {
	w.snapshot = snap
	if len(w.selectedApps) > 0 {
		r := w.pred.WhatIf(snap, w.selectedApps)
		w.result = &r
	}
}

func (w *WhatIfModel) SetSelectedApps(apps []string) {
	w.selectedApps = apps
	if len(apps) == 0 { w.result = nil; return }
	r := w.pred.WhatIf(w.snapshot, apps)
	w.result = &r
}

func (w *WhatIfModel) Update(msg tea.Msg) (PanelModel, tea.Cmd) {
	if !w.focused { return w, nil }
	if km, ok := msg.(tea.KeyMsg); ok {
		if resolveAction(DefaultKeyMap, km) == ActionClearWhatIf {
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
	green := lipgloss.NewStyle().Foreground(pal[theme.ColorSuccess]).Bold(true)
	title := lipgloss.NewStyle().Bold(true).Foreground(pal[theme.ColorPrimary]).Render("What-If")

	var b strings.Builder
	b.WriteString(title)
	b.WriteString("\n")

	if w.result == nil || len(w.selectedApps) == 0 {
		b.WriteString(muted.Render("Select apps"))
		b.WriteString("\n")
		b.WriteString(muted.Render("with Space"))
	} else {
		// Truncate app list to fit
		maxW := w.width - 6
		if maxW < 10 { maxW = 10 }
		apps := strings.Join(w.selectedApps, ", ")
		if len(apps) > maxW {
			apps = apps[:maxW-1] + "…"
		}
		b.WriteString(muted.Render(apps))
		b.WriteString("\n\n")
		b.WriteString(muted.Render("now   "))
		b.WriteString(text.Render(fmt.Sprintf("%.1fW %s", w.snapshot.Battery.DrainWatts, formatTimeRemaining(w.snapshot.TimeRemainingMin))))
		b.WriteString("\n")
		b.WriteString(green.Render("after "))
		b.WriteString(green.Render(fmt.Sprintf("%.1fW %s", w.result.NewWatts, formatTimeRemaining(w.result.NewTimeRemMin))))
		if w.result.GainMin > 0 {
			b.WriteString("\n\n")
			b.WriteString(green.Render(fmt.Sprintf("+%s", formatTimeRemaining(w.result.GainMin))))
		}
	}

	return bordered(w.theme, w.width, w.height, w.focused).Render(b.String())
}
