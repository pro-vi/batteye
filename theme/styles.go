package theme

import "github.com/charmbracelet/lipgloss"

type ColorToken string

const (
	ColorBackground ColorToken = "background"
	ColorSurface    ColorToken = "surface"
	ColorPrimary    ColorToken = "primary"
	ColorSuccess    ColorToken = "success"
	ColorWarning    ColorToken = "warning"
	ColorDanger     ColorToken = "danger"
	ColorMuted      ColorToken = "muted"
)

type StyleToken string

const (
	StyleHeaderTitle      StyleToken = "header_title"
	StylePanelTitle       StyleToken = "panel_title"
	StyleTableRowNormal   StyleToken = "table_row_normal"
	StyleTableRowSelected StyleToken = "table_row_selected"
	StyleAlertCritical    StyleToken = "alert_critical"
	StyleHelpHint         StyleToken = "help_hint"
)

type Theme interface {
	Palette() map[ColorToken]lipgloss.Color
	Style(token StyleToken) lipgloss.Style
}

// ---------------------------------------------------------------------------
// DefaultTheme implementation
// ---------------------------------------------------------------------------

// DefaultTheme is a dark blue-black theme suitable for terminal display.
type DefaultTheme struct {
	palette map[ColorToken]lipgloss.Color
	styles  map[StyleToken]lipgloss.Style
}

// NewDefaultTheme creates the default theme with a Tokyo-Night-inspired palette.
func NewDefaultTheme() *DefaultTheme {
	palette := map[ColorToken]lipgloss.Color{
		ColorBackground: lipgloss.Color("#1a1b26"),
		ColorSurface:    lipgloss.Color("#24283b"),
		ColorPrimary:    lipgloss.Color("#7aa2f7"),
		ColorSuccess:    lipgloss.Color("#9ece6a"),
		ColorWarning:    lipgloss.Color("#e0af68"),
		ColorDanger:     lipgloss.Color("#f7768e"),
		ColorMuted:      lipgloss.Color("#565f89"),
	}

	text := lipgloss.Color("#c0caf5")

	styles := map[StyleToken]lipgloss.Style{
		StyleHeaderTitle:      lipgloss.NewStyle().Bold(true).Foreground(palette[ColorPrimary]),
		StylePanelTitle:       lipgloss.NewStyle().Bold(true).Foreground(palette[ColorPrimary]).Underline(true),
		StyleTableRowNormal:   lipgloss.NewStyle().Foreground(text),
		StyleTableRowSelected: lipgloss.NewStyle().Foreground(palette[ColorPrimary]).Bold(true).Background(palette[ColorSurface]),
		StyleAlertCritical:    lipgloss.NewStyle().Bold(true).Foreground(palette[ColorDanger]),
		StyleHelpHint:         lipgloss.NewStyle().Foreground(palette[ColorMuted]).Italic(true),
	}

	return &DefaultTheme{palette: palette, styles: styles}
}

func (t *DefaultTheme) Palette() map[ColorToken]lipgloss.Color {
	return t.palette
}

func (t *DefaultTheme) Style(token StyleToken) lipgloss.Style {
	if s, ok := t.styles[token]; ok {
		return s
	}
	return lipgloss.NewStyle()
}
