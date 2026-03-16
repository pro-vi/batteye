package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"batteye/model"
	"batteye/theme"
)

type ProcessModel struct {
	theme    theme.Theme
	groups   []model.AppGroup
	cursor   int
	expanded map[int]bool
	selected map[int]bool
	sortBy   string
	focused  bool
	width    int
	height   int
}

func NewProcessModel(th theme.Theme) *ProcessModel {
	return &ProcessModel{
		theme:    th,
		expanded: make(map[int]bool),
		selected: make(map[int]bool),
		sortBy:   "watts",
	}
}

func (p *ProcessModel) Panel() Panel                           { return PanelProcesses }
func (p *ProcessModel) SetFocused(focused bool)                { p.focused = focused }
func (p *ProcessModel) SetSize(width int, height int)          { p.width = width; p.height = height }
func (p *ProcessModel) SetSnapshot(snap model.DisplaySnapshot) {
	p.groups = snap.AppGroups
	p.sortGroups()
	if total := p.rowCount(); p.cursor >= total && total > 0 {
		p.cursor = total - 1
	}
}

func (p *ProcessModel) SelectedAppNames() []string {
	var names []string
	for i, g := range p.groups {
		if p.selected[i] {
			names = append(names, g.Name)
		}
	}
	return names
}

func (p *ProcessModel) Update(msg tea.Msg) (PanelModel, tea.Cmd) {
	if !p.focused {
		return p, nil
	}
	switch msg := msg.(type) {
	case tea.KeyMsg:
		action := resolveAction(DefaultKeyMap, msg)
		switch action {
		case ActionDown:
			p.moveCursor(1)
		case ActionUp:
			p.moveCursor(-1)
		case ActionExpand:
			if gi := p.groupIndexAtCursor(); gi >= 0 {
				p.expanded[gi] = true
			}
		case ActionCollapse:
			if gi := p.groupIndexAtCursor(); gi >= 0 {
				delete(p.expanded, gi)
			}
		case ActionSelect:
			if gi := p.groupIndexAtCursor(); gi >= 0 {
				if p.selected[gi] {
					delete(p.selected, gi)
				} else {
					p.selected[gi] = true
				}
			}
		case ActionSort:
			p.cycleSort()
		case ActionSelectAll:
			p.toggleSelectAll()
		case ActionJumpTop:
			p.cursor = 0
		case ActionJumpBottom:
			if total := p.rowCount(); total > 0 {
				p.cursor = total - 1
			}
		}
	}
	return p, nil
}

func (p *ProcessModel) View() string {
	pal := p.theme.Palette()
	muted := lipgloss.NewStyle().Foreground(pal[theme.ColorMuted])
	text := lipgloss.NewStyle().Foreground(lipgloss.Color("#c0caf5"))
	highlight := lipgloss.NewStyle().Foreground(pal[theme.ColorPrimary]).Bold(true)
	selMark := lipgloss.NewStyle().Foreground(pal[theme.ColorSuccess]).Bold(true)

	if len(p.groups) == 0 {
		content := muted.Render("  Waiting for data...")
		return panelBox(p.theme, "Processes", content, p.width, p.height, p.focused)
	}

	innerW := p.width - 4 // border + padding
	if innerW < 40 {
		innerW = 40
	}

	var b strings.Builder

	// Column header
	hdr := fmt.Sprintf(" %-20s %7s %7s %7s", "App", "CPU%", "Watts", "Cost")
	b.WriteString(muted.Render(hdr))
	b.WriteString("\n")
	b.WriteString(muted.Render(strings.Repeat("─", innerW)))
	b.WriteString("\n")

	// Build rows
	type viewRow struct {
		text    string
		isCur   bool
		isChild bool
	}
	var rows []viewRow

	for gi, g := range p.groups {
		// Icon
		icon := "▸"
		if p.expanded[gi] {
			icon = "▾"
		}

		// Selection marker
		sel := " "
		if p.selected[gi] {
			sel = "●"
		}

		// CPU color
		cpuColor := pal[theme.ColorSuccess]
		if g.TotalCPUPct > 50 {
			cpuColor = pal[theme.ColorDanger]
		} else if g.TotalCPUPct > 20 {
			cpuColor = pal[theme.ColorWarning]
		}
		cpuStyle := lipgloss.NewStyle().Foreground(cpuColor)

		wattColor := pal[theme.ColorMuted]
		if g.EstWatts > 5 {
			wattColor = pal[theme.ColorDanger]
		} else if g.EstWatts > 1 {
			wattColor = pal[theme.ColorWarning]
		}
		wattStyle := lipgloss.NewStyle().Foreground(wattColor)

		costStr := ""
		if g.CostMinPerHour > 0.1 {
			costStr = fmt.Sprintf("%.0fm/h", g.CostMinPerHour)
		}

		line := fmt.Sprintf("%s%s %-18s %s %s %7s",
			sel, icon,
			truncate(g.Name, 18),
			cpuStyle.Render(fmt.Sprintf("%6.1f%%", g.TotalCPUPct)),
			wattStyle.Render(fmt.Sprintf("%6.1fW", g.EstWatts)),
			costStr,
		)

		rows = append(rows, viewRow{text: line, isCur: len(rows) == p.cursor})

		if p.expanded[gi] {
			for ci, inst := range g.Instances {
				tree := "├─"
				if ci == len(g.Instances)-1 {
					tree = "└─"
				}
				childLine := fmt.Sprintf("  %s %-16s %6.1f%%  pid:%d",
					tree, truncate(inst.Name, 16), inst.CPUPct, inst.PID)
				rows = append(rows, viewRow{text: childLine, isCur: len(rows) == p.cursor, isChild: true})
			}
		}
	}

	// Viewport
	maxRows := p.height - 5 // border + header + separator + scroll indicator
	if maxRows < 3 {
		maxRows = 3
	}
	startRow := 0
	if len(rows) > maxRows {
		startRow = p.cursor - maxRows/3
		if startRow < 0 {
			startRow = 0
		}
		if startRow+maxRows > len(rows) {
			startRow = len(rows) - maxRows
		}
	}
	endRow := startRow + maxRows
	if endRow > len(rows) {
		endRow = len(rows)
	}

	for _, vr := range rows[startRow:endRow] {
		style := text
		if vr.isChild {
			style = muted
		}
		if vr.isCur && p.focused {
			if p.selected[p.groupIndexAtCursor()] {
				style = selMark
			} else {
				style = highlight
			}
			b.WriteString(style.Render("▸" + vr.text[1:]))
		} else {
			b.WriteString(style.Render(vr.text))
		}
		b.WriteString("\n")
	}

	// Scroll + sort indicator
	sortLabel := p.sortBy
	if len(rows) > maxRows {
		pct := startRow * 100 / (len(rows) - maxRows)
		b.WriteString(muted.Render(fmt.Sprintf(" %d/%d (%d%%)  sort:%s", startRow+1, len(rows), pct, sortLabel)))
	} else {
		b.WriteString(muted.Render(fmt.Sprintf(" %d items  sort:%s", len(rows), sortLabel)))
	}

	return panelBox(p.theme, "Processes", b.String(), p.width, p.height, p.focused)
}

// --- unchanged model logic below ---

func (p *ProcessModel) rowCount() int {
	count := 0
	for gi, g := range p.groups {
		count++
		if p.expanded[gi] {
			count += len(g.Instances)
		}
	}
	return count
}

func (p *ProcessModel) groupIndexAtCursor() int {
	row := 0
	for gi, g := range p.groups {
		if row == p.cursor {
			return gi
		}
		row++
		if p.expanded[gi] {
			for range g.Instances {
				if row == p.cursor {
					return gi
				}
				row++
			}
		}
	}
	return -1
}

func (p *ProcessModel) moveCursor(delta int) {
	total := p.rowCount()
	if total == 0 {
		return
	}
	p.cursor += delta
	if p.cursor < 0 {
		p.cursor = 0
	}
	if p.cursor >= total {
		p.cursor = total - 1
	}
}

func (p *ProcessModel) cycleSort() {
	switch p.sortBy {
	case "watts":
		p.sortBy = "cpu"
	case "cpu":
		p.sortBy = "name"
	default:
		p.sortBy = "watts"
	}
	p.sortGroups()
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
	allSelected := true
	for i := range p.groups {
		if !p.selected[i] {
			allSelected = false
			break
		}
	}
	if allSelected {
		p.selected = make(map[int]bool)
	} else {
		for i := range p.groups {
			p.selected[i] = true
		}
	}
}

func resolveAction(km KeyMap, key tea.KeyMsg) KeyAction {
	keyStr := key.String()
	for action, bindings := range km.Bindings {
		for _, b := range bindings {
			if matchKey(b, keyStr) {
				return action
			}
		}
	}
	return ""
}

func matchKey(binding, actual string) bool {
	if binding == actual {
		return true
	}
	if binding == "space" && actual == " " {
		return true
	}
	return false
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}
