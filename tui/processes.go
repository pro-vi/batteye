package tui

import (
	"fmt"
	"sort"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"batteye/model"
	"batteye/theme"
)

type ProcessModel struct {
	theme    theme.Theme
	groups   []model.AppGroup
	selected map[int]bool
	sortBy   string
	focused  bool
	width    int
	height   int
	table    table.Model
}

func NewProcessModel(th theme.Theme) *ProcessModel {
	pal := th.Palette()
	t := table.New(table.WithFocused(true))

	s := table.DefaultStyles()
	s.Header = lipgloss.NewStyle().
		Bold(true).
		Foreground(pal[theme.ColorPrimary]).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(pal[theme.ColorMuted]).
		BorderBottom(true)
	s.Selected = lipgloss.NewStyle().
		Foreground(pal[theme.ColorPrimary]).Bold(true)
	s.Cell = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#c0caf5"))
	t.SetStyles(s)

	return &ProcessModel{
		theme:    th,
		selected: make(map[int]bool),
		sortBy:   "watts",
		table:    t,
	}
}

func (p *ProcessModel) Panel() Panel            { return PanelProcesses }
func (p *ProcessModel) SetFocused(focused bool)  {
	p.focused = focused
	if focused { p.table.Focus() } else { p.table.Blur() }
}

func (p *ProcessModel) SetSize(width int, height int) {
	p.width = width
	p.height = height
	// border(2) + title(1) + table-header(1) + footer(1) = 5 overhead
	tableRows := height - 5
	if tableRows < 1 { tableRows = 1 }
	p.table.SetHeight(tableRows)

	// Table width = panel width minus border (2)
	tw := width - 2
	if tw < 30 { tw = 30 }
	appW := tw - 18 // 2 (sel) + 8 (cpu) + 8 (watts) = 18
	if appW < 8 { appW = 8 }
	p.table.SetColumns([]table.Column{
		{Title: "", Width: 2},
		{Title: "App", Width: appW},
		{Title: "CPU%", Width: 8},
		{Title: "Watts", Width: 8},
	})
	p.table.SetWidth(tw)
}

func (p *ProcessModel) SetSnapshot(snap model.DisplaySnapshot) {
	p.groups = snap.AppGroups
	p.sortGroups()
	p.rebuildRows()
}

func (p *ProcessModel) SelectedAppNames() []string {
	var names []string
	for i, g := range p.groups {
		if p.selected[i] { names = append(names, g.Name) }
	}
	return names
}

func (p *ProcessModel) Update(msg tea.Msg) (PanelModel, tea.Cmd) {
	if !p.focused { return p, nil }
	if km, ok := msg.(tea.KeyMsg); ok {
		switch resolveAction(DefaultKeyMap, km) {
		case ActionSelect:
			gi := p.table.Cursor()
			if gi >= 0 && gi < len(p.groups) {
				if p.selected[gi] { delete(p.selected, gi) } else { p.selected[gi] = true }
				p.rebuildRows()
			}
			return p, nil
		case ActionSort:
			p.cycleSort()
			return p, nil
		case ActionSelectAll:
			p.toggleSelectAll()
			p.rebuildRows()
			return p, nil
		}
	}
	var cmd tea.Cmd
	p.table, cmd = p.table.Update(msg)
	return p, cmd
}

func (p *ProcessModel) View() string {
	pal := p.theme.Palette()
	muted := lipgloss.NewStyle().Foreground(pal[theme.ColorMuted])
	title := lipgloss.NewStyle().Bold(true).Foreground(pal[theme.ColorPrimary]).Render("Processes")

	if len(p.groups) == 0 {
		content := lipgloss.JoinVertical(lipgloss.Left, title, muted.Render("  waiting for data..."))
		return bordered(p.theme, p.width, p.height, p.focused).Render(content)
	}

	footer := muted.Render(fmt.Sprintf(" %d apps  sort:%s", len(p.groups), p.sortBy))
	content := lipgloss.JoinVertical(lipgloss.Left, title, p.table.View(), footer)
	return bordered(p.theme, p.width, p.height, p.focused).Render(content)
}

func (p *ProcessModel) rebuildRows() {
	rows := make([]table.Row, 0, len(p.groups))
	for gi, g := range p.groups {
		sel := " "
		if p.selected[gi] { sel = "●" }
		rows = append(rows, table.Row{
			sel,
			truncate(g.Name, 22),
			fmt.Sprintf("%5.1f%%", g.TotalCPUPct),
			fmt.Sprintf("%5.1fW", g.EstWatts),
		})
	}
	p.table.SetRows(rows)
}

func (p *ProcessModel) cycleSort() {
	switch p.sortBy {
	case "watts": p.sortBy = "cpu"
	case "cpu": p.sortBy = "name"
	default: p.sortBy = "watts"
	}
	p.sortGroups()
	p.rebuildRows()
}

func (p *ProcessModel) sortGroups() {
	switch p.sortBy {
	case "cpu":
		sort.Slice(p.groups, func(i, j int) bool { return p.groups[i].TotalCPUPct > p.groups[j].TotalCPUPct })
	case "name":
		sort.Slice(p.groups, func(i, j int) bool { return p.groups[i].Name < p.groups[j].Name })
	default:
		sort.Slice(p.groups, func(i, j int) bool { return p.groups[i].EstWatts > p.groups[j].EstWatts })
	}
}

func (p *ProcessModel) toggleSelectAll() {
	all := len(p.groups) > 0
	for i := range p.groups { if !p.selected[i] { all = false; break } }
	if all {
		p.selected = make(map[int]bool)
	} else {
		for i := range p.groups { p.selected[i] = true }
	}
}

func resolveAction(km KeyMap, key tea.KeyMsg) KeyAction {
	s := key.String()
	for a, bs := range km.Bindings {
		for _, b := range bs {
			if b == s || (b == "space" && s == " ") { return a }
		}
	}
	return ""
}

func matchKey(binding, actual string) bool {
	return binding == actual || (binding == "space" && actual == " ")
}
