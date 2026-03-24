package tui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"batteye/collector"
	"batteye/model"
	"batteye/theme"
)

type Panel int

const (
	PanelHeader Panel = iota
	PanelProcesses
	PanelWhatIf
	PanelAlerts
)

type ViewMode string

const (
	ViewModeDashboard ViewMode = "dashboard"
	ViewModeReport    ViewMode = "report"
)

type KeyAction string

const (
	ActionUp           KeyAction = "up"
	ActionDown         KeyAction = "down"
	ActionExpand       KeyAction = "expand"
	ActionCollapse     KeyAction = "collapse"
	ActionSelect       KeyAction = "select"
	ActionCyclePanels  KeyAction = "cycle_panels"
	ActionSort         KeyAction = "sort"
	ActionClearWhatIf  KeyAction = "clear_whatif"
	ActionSelectAll    KeyAction = "select_all"
	ActionJumpTop      KeyAction = "jump_top"
	ActionJumpBottom   KeyAction = "jump_bottom"
	ActionToggleDaemon KeyAction = "toggle_daemon"
	ActionSwitchReport KeyAction = "switch_report"
	ActionQuit         KeyAction = "quit"
	ActionHelp         KeyAction = "help"
)

type KeyMap struct {
	Bindings map[KeyAction][]string
}

var DefaultKeyMap = KeyMap{
	Bindings: map[KeyAction][]string{
		ActionUp:           {"k"},
		ActionDown:         {"j"},
		ActionExpand:       {"l"},
		ActionCollapse:     {"h"},
		ActionSelect:       {"space", "enter"},
		ActionCyclePanels:  {"tab"},
		ActionSort:         {"s"},
		ActionClearWhatIf:  {"x"},
		ActionSelectAll:    {"a"},
		ActionJumpTop:      {"g"},
		ActionJumpBottom:   {"G"},
		ActionToggleDaemon: {"d"},
		ActionSwitchReport: {"r"},
		ActionQuit:         {"q"},
		ActionHelp:         {"?"},
	},
}

type TickMsg struct {
	At time.Time
}

type SampleUpdatedMsg struct {
	Snap model.DisplaySnapshot
}

type AlertsUpdatedMsg struct {
	Assertions []collector.SleepAssertion
	Warnings   []string
}

type SizeMsg struct {
	Width  int
	Height int
}

type RuntimeCommand string

const (
	RuntimeCommandToggleDaemon RuntimeCommand = "toggle_daemon"
	RuntimeCommandSwitchReport RuntimeCommand = "switch_report"
)

type RuntimeCommandMsg struct {
	Command RuntimeCommand
}

type PanelModel interface {
	Panel() Panel
	SetFocused(focused bool)
	SetSize(width int, height int)
	SetSnapshot(snap model.DisplaySnapshot)
	Update(msg tea.Msg) (PanelModel, tea.Cmd)
	View() string
}

type AppModel interface {
	tea.Model
	ActivePanelID() Panel
	CurrentViewMode() ViewMode
	KeyMap() KeyMap
}

type RuntimeCommandSink interface {
	EnqueueRuntimeCommand(cmd RuntimeCommandMsg) error
}

type App struct {
	ActivePanel  Panel
	ViewMode     ViewMode
	Predictor    model.Predictor
	Snapshot     model.DisplaySnapshot
	Width        int
	Height       int
	Panels       map[Panel]PanelModel
	RuntimeQueue chan RuntimeCommandMsg
	showHelp     bool
	theme        theme.Theme
}

// navigablePanels defines the order for tab-cycling (header is not navigable).
var navigablePanels = []Panel{PanelProcesses, PanelWhatIf}

// NewApp creates the root TUI model with all four panels.
func NewApp(pred model.Predictor, th theme.Theme) *App {
	panels := map[Panel]PanelModel{
		PanelHeader:    NewHeaderModel(th),
		PanelProcesses: NewProcessModel(th),
		PanelWhatIf:    NewWhatIfModel(th, pred),
		PanelAlerts:    NewAlertsModel(th),
	}

	// Set initial focus on processes panel.
	panels[PanelProcesses].SetFocused(true)

	return &App{
		ActivePanel:  PanelProcesses,
		ViewMode:     ViewModeDashboard,
		Predictor:    pred,
		Panels:       panels,
		RuntimeQueue: make(chan RuntimeCommandMsg, 16),
		theme:        th,
	}
}

// ActivePanelID returns the currently active panel.
func (a *App) ActivePanelID() Panel { return a.ActivePanel }

// CurrentViewMode returns the current view mode.
func (a *App) CurrentViewMode() ViewMode { return a.ViewMode }

// KeyMap returns the key bindings.
func (a *App) KeyMap() KeyMap { return DefaultKeyMap }

// Init returns the initial tick command.
func (a *App) Init() tea.Cmd {
	return tickCmd()
}

// Update handles messages and dispatches to panels.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.Width = msg.Width
		a.Height = msg.Height
		a.distributeSizes()
		return a, nil

	case SampleUpdatedMsg:
		a.Snapshot = msg.Snap
		for _, p := range a.Panels {
			p.SetSnapshot(msg.Snap)
		}
		// Sync selected apps from process panel to what-if panel.
		a.syncWhatIf()
		return a, nil

	case AlertsUpdatedMsg:
		if ap, ok := a.Panels[PanelAlerts].(*AlertsModel); ok {
			ap.SetAlerts(msg.Assertions, msg.Warnings)
		}
		return a, nil

	case TickMsg:
		return a, tickCmd()

	case tea.KeyMsg:
		action := resolveAction(DefaultKeyMap, msg)
		switch action {
		case ActionQuit:
			return a, tea.Quit

		case ActionCyclePanels:
			a.cyclePanels()
			return a, nil

		case ActionHelp:
			a.showHelp = !a.showHelp
			return a, nil

		case ActionToggleDaemon:
			a.pushRuntimeCommand(RuntimeCommandMsg{Command: RuntimeCommandToggleDaemon})
			return a, nil

		case ActionSwitchReport:
			a.pushRuntimeCommand(RuntimeCommandMsg{Command: RuntimeCommandSwitchReport})
			return a, nil

		default:
			// Forward to active panel.
			if p, ok := a.Panels[a.ActivePanel]; ok {
				updated, cmd := p.Update(msg)
				a.Panels[a.ActivePanel] = updated
				// After process panel update, sync what-if selection.
				if a.ActivePanel == PanelProcesses {
					a.syncWhatIf()
				}
				return a, cmd
			}
		}
	}

	return a, nil
}

// View composes all panels into the final layout.
func (a *App) View() string {
	headerView := a.Panels[PanelHeader].View()
	processView := a.Panels[PanelProcesses].View()
	whatifView := a.Panels[PanelWhatIf].View()
	alertsView := a.Panels[PanelAlerts].View()

	_ = alertsView // alerts panel removed — warnings folded into header

	var middleSection string
	if a.Width >= 80 {
		middleSection = lipgloss.JoinHorizontal(lipgloss.Top, processView, whatifView)
	} else {
		middleSection = lipgloss.JoinVertical(lipgloss.Left, processView, whatifView)
	}

	helpBar := a.renderHelpBar()

	var composed string
	if a.showHelp {
		composed = lipgloss.JoinVertical(lipgloss.Left,
			headerView, middleSection, helpBar, a.renderHelpOverlay())
	} else {
		composed = lipgloss.JoinVertical(lipgloss.Left,
			headerView, middleSection, helpBar)
	}

	// Final clamp: guarantee output fits exactly in terminal dimensions.
	return lipgloss.Place(a.Width, a.Height, lipgloss.Left, lipgloss.Top, composed)
}

func (a *App) cyclePanels() {
	// Unfocus current panel.
	if p, ok := a.Panels[a.ActivePanel]; ok {
		p.SetFocused(false)
	}

	// Find current in navigable list and advance.
	for i, pid := range navigablePanels {
		if pid == a.ActivePanel {
			next := (i + 1) % len(navigablePanels)
			a.ActivePanel = navigablePanels[next]
			break
		}
	}

	// Focus new panel.
	if p, ok := a.Panels[a.ActivePanel]; ok {
		p.SetFocused(true)
	}
}

func (a *App) distributeSizes() {
	headerH := 4
	helpH := 1
	middleH := a.Height - headerH - helpH
	if middleH < 6 {
		middleH = 6
	}

	a.Panels[PanelHeader].SetSize(a.Width, headerH)

	if a.Width >= 80 {
		procW := a.Width * 65 / 100
		wifW := a.Width - procW
		a.Panels[PanelProcesses].SetSize(procW, middleH)
		a.Panels[PanelWhatIf].SetSize(wifW, middleH)
	} else {
		a.Panels[PanelProcesses].SetSize(a.Width, middleH*2/3)
		a.Panels[PanelWhatIf].SetSize(a.Width, middleH/3)
	}
}

func (a *App) syncWhatIf() {
	proc, ok := a.Panels[PanelProcesses].(*ProcessModel)
	if !ok {
		return
	}
	wif, ok := a.Panels[PanelWhatIf].(*WhatIfModel)
	if !ok {
		return
	}
	wif.SetSelectedApps(proc.SelectedAppNames())
}

func (a *App) pushRuntimeCommand(cmd RuntimeCommandMsg) {
	select {
	case a.RuntimeQueue <- cmd:
	default:
		// Queue full, drop.
	}
}

func (a *App) renderHelpBar() string {
	pal := a.theme.Palette()
	key := lipgloss.NewStyle().Foreground(pal[theme.ColorPrimary]).Bold(true)
	desc := lipgloss.NewStyle().Foreground(pal[theme.ColorMuted])

	items := []struct{ k, d string }{
		{"j/k", "nav"}, {"space", "select"}, {"l/h", "expand"},
		{"s", "sort"}, {"tab", "panel"}, {"q", "quit"}, {"?", "help"},
	}
	var parts []string
	for _, item := range items {
		parts = append(parts, key.Render(item.k)+desc.Render(":"+item.d))
	}
	return " " + lipgloss.JoinHorizontal(lipgloss.Center, joinWithSep(parts, "  ")...)
}

func joinWithSep(parts []string, sep string) []string {
	if len(parts) == 0 {
		return nil
	}
	var result []string
	for i, p := range parts {
		if i > 0 {
			result = append(result, sep)
		}
		result = append(result, p)
	}
	return result
}

func (a *App) renderHelpOverlay() string {
	pal := a.theme.Palette()
	key := lipgloss.NewStyle().Foreground(pal[theme.ColorPrimary]).Bold(true)
	desc := lipgloss.NewStyle().Foreground(lipgloss.Color("#c0caf5"))
	binds := []struct{ k, d string }{
		{"j/k", "navigate up/down"}, {"h/l", "collapse/expand"},
		{"space", "toggle selection"}, {"s", "cycle sort"},
		{"a", "select/deselect all"}, {"g/G", "jump top/bottom"},
		{"tab", "cycle panels"}, {"x", "clear what-if"},
		{"d", "toggle daemon"}, {"q", "quit"}, {"?", "close help"},
	}
	var lines []string
	for _, b := range binds {
		lines = append(lines, fmt.Sprintf("  %s  %s", key.Render(fmt.Sprintf("%-6s", b.k)), desc.Render(b.d)))
	}
	content := lipgloss.JoinVertical(lipgloss.Left, lines...)
	return bordered(a.theme, 40, len(binds)+3, false).Render(content)
}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return TickMsg{At: t}
	})
}

// Compile-time interface assertions.
var _ tea.Model = (*App)(nil)
var _ AppModel = (*App)(nil)
