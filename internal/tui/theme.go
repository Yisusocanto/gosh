package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Palette defines a cohesive modern dark color system ("Midnight Indigo & Mint").
var (
	colorBgSurface  = lipgloss.Color("#161925")
	colorBgElevated = lipgloss.Color("#1E2235")
	colorBgSelected = lipgloss.Color("#292F4D")
	colorBorder     = lipgloss.Color("#313854")
	colorBorderGlow = lipgloss.Color("#7C6CF6")

	colorPrimary   = lipgloss.Color("#8B7CF6") // Electric indigo
	colorSecondary = lipgloss.Color("#38BDF8") // Crisp cyan
	colorSuccess   = lipgloss.Color("#34D399") // Mint emerald
	colorWarning   = lipgloss.Color("#FBBF24") // Warm amber
	colorDanger    = lipgloss.Color("#FB7185") // Coral rose

	colorText       = lipgloss.Color("#F1F5F9")
	colorTextSubtle = lipgloss.Color("#94A3B8")
	colorTextMuted  = lipgloss.Color("#64748B")
	colorDarkText   = lipgloss.Color("#0F172A")
)

// Styles holds reusable Lip Gloss styles across all screens and components.
type Styles struct {
	BrandBadge     lipgloss.Style
	ServerBadge    lipgloss.Style
	PathBadge      lipgloss.Style
	StatusOnline   lipgloss.Style
	StatusBusy     lipgloss.Style
	TabActive      lipgloss.Style
	TabInactive    lipgloss.Style
	ScopeBadge     lipgloss.Style
	Panel          lipgloss.Style
	Card           lipgloss.Style
	CardTitle      lipgloss.Style
	TableHeader    lipgloss.Style
	RowNormal      lipgloss.Style
	RowSelected    lipgloss.Style
	PillRunning    lipgloss.Style
	PillStopped    lipgloss.Style
	PillRestarting lipgloss.Style
	PillDanger     lipgloss.Style
	PillInfo       lipgloss.Style
	ToastSuccess   lipgloss.Style
	ToastError     lipgloss.Style
	ToastInfo      lipgloss.Style
	FooterKey      lipgloss.Style
	FooterDesc     lipgloss.Style
	ModalBox       lipgloss.Style
	ModalDangerBox lipgloss.Style
	ModalTitle     lipgloss.Style
	InputLabel     lipgloss.Style
	InputFocused   lipgloss.Style
	InputBlurred   lipgloss.Style
	Muted          lipgloss.Style
	Subtle         lipgloss.Style
	Bold           lipgloss.Style
}

func defaultStyles() Styles {
	return Styles{
		BrandBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorDarkText).
			Background(colorPrimary).
			Padding(0, 1),
		ServerBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText).
			Background(colorBgElevated).
			Padding(0, 1),
		PathBadge: lipgloss.NewStyle().
			Foreground(colorSecondary).
			Background(colorBgElevated).
			Padding(0, 1),
		StatusOnline: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorSuccess).
			Padding(0, 1),
		StatusBusy: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorWarning).
			Padding(0, 1),

		TabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText).
			Background(colorPrimary).
			Padding(0, 2),
		TabInactive: lipgloss.NewStyle().
			Foreground(colorTextSubtle).
			Background(colorBgSurface).
			Padding(0, 2),
		ScopeBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorSecondary).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1),

		Panel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1),
		Card: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1),
		CardTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary),

		TableHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorTextMuted).
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderForeground(colorBorder),
		RowNormal: lipgloss.NewStyle().
			Foreground(colorText),
		RowSelected: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText).
			Background(colorBgSelected),

		PillRunning: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorSuccess),
		PillStopped: lipgloss.NewStyle().
			Foreground(colorTextMuted),
		PillRestarting: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorWarning),
		PillDanger: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorDanger),
		PillInfo: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorSecondary),

		ToastSuccess: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorSuccess),
		ToastError: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorDanger),
		ToastInfo: lipgloss.NewStyle().
			Foreground(colorSecondary),

		FooterKey: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary),
		FooterDesc: lipgloss.NewStyle().
			Foreground(colorTextSubtle),

		ModalBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorderGlow).
			Background(colorBgSurface).
			Padding(1, 2),
		ModalDangerBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorDanger).
			Background(colorBgSurface).
			Padding(1, 2),
		ModalTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText),

		InputLabel: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorTextSubtle),
		InputFocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorPrimary).
			Padding(0, 1),
		InputBlurred: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1),

		Muted:  lipgloss.NewStyle().Foreground(colorTextMuted),
		Subtle: lipgloss.NewStyle().Foreground(colorTextSubtle),
		Bold:   lipgloss.NewStyle().Bold(true).Foreground(colorText),
	}
}

func progressColor(percent float64) color.Color {
	switch {
	case percent >= 85:
		return colorDanger
	case percent >= 65:
		return colorWarning
	default:
		return colorSuccess
	}
}
