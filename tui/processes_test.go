package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"batteye/model"
	"batteye/theme"
)

func newTestProcessModel() *ProcessModel {
	th := theme.NewDefaultTheme()
	pm := NewProcessModel(th)
	pm.SetFocused(true)
	pm.SetSnapshot(model.DisplaySnapshot{
		AppGroups: []model.AppGroup{
			{
				Name:        "Chrome",
				TotalCPUPct: 45.2,
				EstWatts:    3.4,
				Instances: []model.ProcessInfo{
					{PID: 1234, Name: "chrome", CPUPct: 30.1},
					{PID: 5678, Name: "chrome", CPUPct: 15.1},
				},
			},
			{
				Name:        "Slack",
				TotalCPUPct: 12.0,
				EstWatts:    0.9,
				Instances: []model.ProcessInfo{
					{PID: 2345, Name: "slack", CPUPct: 12.0},
				},
			},
			{
				Name:        "Terminal",
				TotalCPUPct: 5.0,
				EstWatts:    0.3,
				Instances: []model.ProcessInfo{
					{PID: 3456, Name: "terminal", CPUPct: 5.0},
				},
			},
		},
	})
	return pm
}

func sendKey(pm *ProcessModel, r rune) *ProcessModel {
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
	updated, _ := pm.Update(msg)
	return updated.(*ProcessModel)
}

func sendSpecialKey(pm *ProcessModel, kt tea.KeyType) *ProcessModel {
	msg := tea.KeyMsg{Type: kt}
	updated, _ := pm.Update(msg)
	return updated.(*ProcessModel)
}

func TestCursorMovementJK(t *testing.T) {
	pm := newTestProcessModel()

	if pm.cursor != 0 {
		t.Fatalf("expected initial cursor at 0, got %d", pm.cursor)
	}

	// j moves down
	pm = sendKey(pm, 'j')
	if pm.cursor != 1 {
		t.Errorf("after j: expected cursor 1, got %d", pm.cursor)
	}

	pm = sendKey(pm, 'j')
	if pm.cursor != 2 {
		t.Errorf("after 2nd j: expected cursor 2, got %d", pm.cursor)
	}

	// k moves up
	pm = sendKey(pm, 'k')
	if pm.cursor != 1 {
		t.Errorf("after k: expected cursor 1, got %d", pm.cursor)
	}

	// k at top clamps to 0
	pm = sendKey(pm, 'k')
	pm = sendKey(pm, 'k')
	if pm.cursor != 0 {
		t.Errorf("after extra k: expected cursor 0, got %d", pm.cursor)
	}

	// j past end clamps to last
	pm = sendKey(pm, 'j')
	pm = sendKey(pm, 'j')
	pm = sendKey(pm, 'j')
	pm = sendKey(pm, 'j')
	if pm.cursor != 2 {
		t.Errorf("after extra j: expected cursor clamped to 2, got %d", pm.cursor)
	}
}

func TestExpandCollapseHL(t *testing.T) {
	pm := newTestProcessModel()

	// Initially no groups expanded
	if pm.expanded[0] {
		t.Fatal("expected group 0 not expanded initially")
	}

	// l expands group at cursor (group 0)
	pm = sendKey(pm, 'l')
	if !pm.expanded[0] {
		t.Error("expected group 0 to be expanded after l")
	}

	// Now row count should include children: 3 groups + 2 children = 5 rows
	if pm.rowCount() != 5 {
		t.Errorf("expected 5 rows with expanded group, got %d", pm.rowCount())
	}

	// h collapses group at cursor
	pm = sendKey(pm, 'h')
	if pm.expanded[0] {
		t.Error("expected group 0 to be collapsed after h")
	}

	if pm.rowCount() != 3 {
		t.Errorf("expected 3 rows after collapse, got %d", pm.rowCount())
	}
}

func TestSelectDeselectSpace(t *testing.T) {
	pm := newTestProcessModel()

	// Nothing selected initially
	if len(pm.selected) != 0 {
		t.Fatalf("expected no selections initially, got %d", len(pm.selected))
	}

	// space selects group at cursor
	pm = sendSpecialKey(pm, tea.KeySpace)
	if !pm.selected[0] {
		t.Error("expected group 0 selected after space")
	}

	// space again deselects
	pm = sendSpecialKey(pm, tea.KeySpace)
	if pm.selected[0] {
		t.Error("expected group 0 deselected after second space")
	}

	// Move down and select group 1
	pm = sendKey(pm, 'j')
	pm = sendSpecialKey(pm, tea.KeySpace)
	if !pm.selected[1] {
		t.Error("expected group 1 selected")
	}

	names := pm.SelectedAppNames()
	if len(names) != 1 || names[0] != "Slack" {
		t.Errorf("expected selected app 'Slack', got %v", names)
	}
}

func TestSortCycling(t *testing.T) {
	pm := newTestProcessModel()

	if pm.sortBy != "watts" {
		t.Fatalf("expected initial sort 'watts', got %s", pm.sortBy)
	}

	pm = sendKey(pm, 's')
	if pm.sortBy != "cpu" {
		t.Errorf("after 1st s: expected sort 'cpu', got %s", pm.sortBy)
	}

	pm = sendKey(pm, 's')
	if pm.sortBy != "name" {
		t.Errorf("after 2nd s: expected sort 'name', got %s", pm.sortBy)
	}

	pm = sendKey(pm, 's')
	if pm.sortBy != "watts" {
		t.Errorf("after 3rd s: expected sort 'watts' (wrap), got %s", pm.sortBy)
	}
}

func TestSelectAll(t *testing.T) {
	pm := newTestProcessModel()

	// a selects all
	pm = sendKey(pm, 'a')
	for i := range pm.groups {
		if !pm.selected[i] {
			t.Errorf("expected group %d selected after 'a'", i)
		}
	}

	names := pm.SelectedAppNames()
	if len(names) != 3 {
		t.Errorf("expected 3 selected apps, got %d", len(names))
	}

	// a again deselects all
	pm = sendKey(pm, 'a')
	if len(pm.selected) != 0 {
		t.Errorf("expected all deselected after second 'a', got %d selected", len(pm.selected))
	}
}

func TestJumpTopBottom(t *testing.T) {
	pm := newTestProcessModel()

	// G jumps to bottom
	pm = sendKey(pm, 'G')
	if pm.cursor != 2 {
		t.Errorf("after G: expected cursor at 2, got %d", pm.cursor)
	}

	// g jumps to top
	pm = sendKey(pm, 'g')
	if pm.cursor != 0 {
		t.Errorf("after g: expected cursor at 0, got %d", pm.cursor)
	}
}
