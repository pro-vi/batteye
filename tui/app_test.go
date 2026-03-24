package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"batteye/model"
	"batteye/theme"
)

func newTestApp() *App {
	th := theme.NewDefaultTheme()
	pred := model.NewPredictor()
	app := NewApp(pred, th)
	// Simulate WindowSizeMsg so panels get sized before use.
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return app
}

func TestNewAppCreatesAllFourPanels(t *testing.T) {
	app := newTestApp()

	panels := []Panel{PanelHeader, PanelProcesses, PanelWhatIf, PanelAlerts}
	for _, p := range panels {
		if _, ok := app.Panels[p]; !ok {
			t.Errorf("expected panel %d to exist", p)
		}
	}
	if len(app.Panels) != 4 {
		t.Errorf("expected 4 panels, got %d", len(app.Panels))
	}
}

func TestTabCyclesThroughNavigablePanels(t *testing.T) {
	app := newTestApp()

	// Initial state: PanelProcesses
	if app.ActivePanel != PanelProcesses {
		t.Fatalf("expected initial panel PanelProcesses, got %d", app.ActivePanel)
	}

	tabKey := tea.KeyMsg{Type: tea.KeyTab}

	// Tab: Processes -> WhatIf
	m, _ := app.Update(tabKey)
	app = m.(*App)
	if app.ActivePanel != PanelWhatIf {
		t.Errorf("after 1st tab: expected PanelWhatIf, got %d", app.ActivePanel)
	}

	// Tab: WhatIf -> Processes (wrap around, alerts removed)
	m, _ = app.Update(tabKey)
	app = m.(*App)
	if app.ActivePanel != PanelProcesses {
		t.Errorf("after 2nd tab: expected PanelProcesses, got %d", app.ActivePanel)
	}
}

func TestQuitKeyProducesTeaQuit(t *testing.T) {
	app := newTestApp()

	qKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}
	_, cmd := app.Update(qKey)

	if cmd == nil {
		t.Fatal("expected a command from q key, got nil")
	}

	// Execute the command and check it produces a quit message.
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Errorf("expected tea.QuitMsg, got %T", msg)
	}
}

func TestSampleUpdatedMsgPropagatesToAllPanels(t *testing.T) {
	app := newTestApp()

	snap := model.DisplaySnapshot{
		Battery: model.SmoothedBattery{CurrentPct: 75, DrainWatts: 5.0},
		Power:   model.SmoothedPower{PackageW: 10.0, CPUW: 4.0, GPUW: 2.0},
		AppGroups: []model.AppGroup{
			{Name: "TestApp", TotalCPUPct: 20.0, EstWatts: 2.0},
		},
		SystemWatts:      10.0,
		TimeRemainingMin: 120.0,
	}

	msg := SampleUpdatedMsg{Snap: snap}
	m, _ := app.Update(msg)
	app = m.(*App)

	if app.Snapshot.Battery.CurrentPct != 75 {
		t.Errorf("expected app snapshot battery pct 75, got %d", app.Snapshot.Battery.CurrentPct)
	}

	// Verify process panel received the groups.
	proc := app.Panels[PanelProcesses].(*ProcessModel)
	if len(proc.groups) != 1 || proc.groups[0].Name != "TestApp" {
		t.Errorf("expected process panel to have 1 group 'TestApp', got %v", proc.groups)
	}
}

func TestJKForwardedToActivePanel(t *testing.T) {
	app := newTestApp()

	// Give the process panel some data so cursor movement is meaningful.
	snap := model.DisplaySnapshot{
		AppGroups: []model.AppGroup{
			{Name: "App1", EstWatts: 5.0},
			{Name: "App2", EstWatts: 3.0},
			{Name: "App3", EstWatts: 1.0},
		},
	}
	app.Update(SampleUpdatedMsg{Snap: snap})

	proc := app.Panels[PanelProcesses].(*ProcessModel)
	if proc.table.Cursor() != 0 {
		t.Fatalf("expected cursor at 0, got %d", proc.table.Cursor())
	}

	// Press j to move down (handled by bubbles/table)
	jKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}
	app.Update(jKey)

	if proc.table.Cursor() != 1 {
		t.Errorf("after j: expected cursor at 1, got %d", proc.table.Cursor())
	}

	// Press k to move up
	kKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}}
	app.Update(kKey)

	if proc.table.Cursor() != 0 {
		t.Errorf("after k: expected cursor at 0, got %d", proc.table.Cursor())
	}
}

func TestKeymapCoverage(t *testing.T) {
	km := DefaultKeyMap

	expectedActions := []KeyAction{
		ActionUp, ActionDown, ActionExpand, ActionCollapse,
		ActionSelect, ActionCyclePanels, ActionSort, ActionClearWhatIf,
		ActionSelectAll, ActionJumpTop, ActionJumpBottom,
		ActionToggleDaemon, ActionSwitchReport, ActionQuit, ActionHelp,
	}

	for _, action := range expectedActions {
		bindings, ok := km.Bindings[action]
		if !ok || len(bindings) == 0 {
			t.Errorf("action %q has no bindings in DefaultKeyMap", action)
		}
	}

	if len(km.Bindings) != len(expectedActions) {
		t.Errorf("expected %d actions in DefaultKeyMap, got %d", len(expectedActions), len(km.Bindings))
	}
}

func TestDAndRKeysPushRuntimeCommands(t *testing.T) {
	app := newTestApp()

	// Press d
	dKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}}
	app.Update(dKey)

	select {
	case cmd := <-app.RuntimeQueue:
		if cmd.Command != RuntimeCommandToggleDaemon {
			t.Errorf("expected toggle_daemon, got %s", cmd.Command)
		}
	default:
		t.Error("expected runtime command from d key, got nothing")
	}

	// Press r
	rKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}}
	app.Update(rKey)

	select {
	case cmd := <-app.RuntimeQueue:
		if cmd.Command != RuntimeCommandSwitchReport {
			t.Errorf("expected switch_report, got %s", cmd.Command)
		}
	default:
		t.Error("expected runtime command from r key, got nothing")
	}
}

func TestCompileTimeInterfaceAssertions(t *testing.T) {
	// These are compile-time checks. If they compile, the test passes.
	var _ tea.Model = (*App)(nil)
	var _ AppModel = (*App)(nil)
}
