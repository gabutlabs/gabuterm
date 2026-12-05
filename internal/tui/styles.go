package tui

import "github.com/charmbracelet/lipgloss"

var (
	ink       = lipgloss.AdaptiveColor{Light: "#203027", Dark: "#E7EEE8"}
	mutedInk  = lipgloss.AdaptiveColor{Light: "#4C5D52", Dark: "#B3BDB5"}
	borderInk = lipgloss.AdaptiveColor{Light: "#708176", Dark: "#65756B"}
	accentInk = lipgloss.AdaptiveColor{Light: "#286344", Dark: "#A9CE91"}

	primaryStyle = lipgloss.NewStyle().Foreground(ink)
	mutedStyle   = lipgloss.NewStyle().Foreground(mutedInk)
	accentStyle  = lipgloss.NewStyle().Foreground(accentInk).Bold(true)
)

func panel(content string, width int, focused bool) string {
	border := borderInk
	if focused {
		border = accentInk
	}
	contentWidth := max(1, width-4)
	return lipgloss.NewStyle().
		Width(contentWidth).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Padding(0, 1).
		Render(content)
}

func fitLine(value string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(value) <= width {
		return value
	}
	runes := []rune(value)
	for len(runes) > 0 && lipgloss.Width(string(runes))+1 > width {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}

func fitInput(value string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(value) <= width {
		return value
	}
	runes := []rune(value)
	for len(runes) > 0 && lipgloss.Width(string(runes))+1 > width {
		runes = runes[1:]
	}
	return "…" + string(runes)
}
