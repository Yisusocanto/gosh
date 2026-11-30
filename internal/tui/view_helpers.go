package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/Yisusocanto/gosh/internal/docker"
)

func truncate(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return "…"
	}
	return string(runes[:maxLen-1]) + "…"
}

func padRight(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func renderStatusPill(styles Styles, c docker.Container) string {
	switch c.State {
	case "running":
		if c.Health == "unhealthy" {
			return styles.PillDanger.Render("● UNHEALTHY")
		}
		if c.Health == "starting" {
			return styles.PillRestarting.Render("◐ STARTING ")
		}
		return styles.PillRunning.Render("● RUNNING  ")
	case "restarting":
		return styles.PillRestarting.Render("↻ RESTART  ")
	case "paused":
		return styles.PillInfo.Render("⏸ PAUSED   ")
	case "dead":
		return styles.PillDanger.Render("✕ DEAD     ")
	case "created":
		return styles.PillInfo.Render("◌ CREATED  ")
	case "down":
		return styles.PillStopped.Render("◌ DOWN     ")
	default:
		return styles.PillStopped.Render("○ EXITED   ")
	}
}

func renderProgressBar(percent float64, width int) string {
	if width < 8 {
		width = 8
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	filled := int(float64(width) * percent / 100.0)
	if filled > width {
		filled = width
	}
	empty := width - filled

	barColor := progressColor(percent)
	filledStr := lipgloss.NewStyle().Foreground(barColor).Render(strings.Repeat("█", filled))
	emptyStr := lipgloss.NewStyle().Foreground(colorBorder).Render(strings.Repeat("░", empty))
	pctLabel := lipgloss.NewStyle().Bold(true).Foreground(barColor).Render(fmt.Sprintf(" %5.1f%%", percent))

	return filledStr + emptyStr + pctLabel
}

func styleLogLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	errStyle := lipgloss.NewStyle().Foreground(colorDanger)
	warnStyle := lipgloss.NewStyle().Foreground(colorWarning)
	prefixStyle := lipgloss.NewStyle().Foreground(colorSecondary)
	normalStyle := lipgloss.NewStyle().Foreground(colorText)

	out := make([]string, len(lines))
	for i, line := range lines {
		lower := strings.ToLower(line)
		switch {
		case strings.Contains(lower, "error") || strings.Contains(lower, "fatal") || strings.Contains(lower, "panic") || strings.Contains(lower, "exception"):
			out[i] = errStyle.Render(line)
		case strings.Contains(lower, "warn"):
			out[i] = warnStyle.Render(line)
		default:
			if idx := strings.Index(line, " | "); idx > 0 && idx < 36 {
				out[i] = prefixStyle.Render(line[:idx+3]) + normalStyle.Render(line[idx+3:])
			} else {
				out[i] = normalStyle.Render(line)
			}
		}
	}
	return strings.Join(out, "\n")
}

func renderKeyHint(styles Styles, key, desc string) string {
	return styles.FooterKey.Render(key) + " " + styles.FooterDesc.Render(desc)
}

func joinKeyHints(hints ...string) string {
	sep := lipgloss.NewStyle().Foreground(colorBorder).Render("  ·  ")
	return strings.Join(hints, sep)
}
