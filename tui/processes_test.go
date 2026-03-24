package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"batteye/model"
	"batteye/theme"
)

func newTestProcessModel() *ProcessModel {
	th := theme.NewDefaultTheme()
	p := NewProcessModel(th)
	p.SetSize(80, 30)
	p.SetFocused(true)

	snap := model.DisplaySnapshot{
		AppGroups: []model.AppGroup{
			{Name: "Chrome", Coalition: "Chrome", TotalCPUPct: 45, EstWatts: 3.4, CostMinPerHour: 12},
			{Name: "Slack", Coalition: "Slack", TotalCPUPct: 12, EstWatts: 0.9, CostMinPerHour: 3},
			{Name: "VSCode", Coalition: "VSCode", TotalCPUPct: 8, EstWatts: 0.6, CostMinPerHour: 2},
		},
	}
	p.SetSnapshot(snap)
	return p
}

func TestProcessModel_SelectWithSpace(t *testing.T) {
	p := newTestProcessModel()

	space := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}}
	p.Update(space)

	names := p.SelectedAppNames()
	if len(names) != 1 || names[0] != "Chrome" {
		t.Errorf("expected [Chrome] selected, got %v", names)
	}

	p.Update(space)
	names = p.SelectedAppNames()
	if len(names) != 0 {
		t.Errorf("expected empty selection, got %v", names)
	}
}

func TestProcessModel_SortCycle(t *testing.T) {
	p := newTestProcessModel()

	if p.sortBy != "watts" {
		t.Fatalf("initial sort should be watts, got %s", p.sortBy)
	}

	sKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}}
	p.Update(sKey)
	if p.sortBy != "cpu" {
		t.Errorf("after 1st s: expected cpu, got %s", p.sortBy)
	}

	p.Update(sKey)
	if p.sortBy != "name" {
		t.Errorf("after 2nd s: expected name, got %s", p.sortBy)
	}

	p.Update(sKey)
	if p.sortBy != "watts" {
		t.Errorf("after 3rd s: expected watts, got %s", p.sortBy)
	}
}

func TestProcessModel_SelectAll(t *testing.T) {
	p := newTestProcessModel()

	aKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}}
	p.Update(aKey)

	names := p.SelectedAppNames()
	if len(names) != 3 {
		t.Errorf("expected 3 selected, got %d", len(names))
	}

	p.Update(aKey)
	names = p.SelectedAppNames()
	if len(names) != 0 {
		t.Errorf("expected 0 selected, got %d", len(names))
	}
}

func TestProcessModel_ViewRendersTable(t *testing.T) {
	p := newTestProcessModel()
	view := p.View()
	if len(view) == 0 {
		t.Error("view should not be empty")
	}
}
