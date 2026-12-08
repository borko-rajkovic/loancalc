package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type baseField struct {
	label string
	hint  string
	value string // starting value
	whole bool   // whole number rather than money or percent
}

var baseFields = []baseField{
	{"Loan amount", "The amount you originally borrowed.", "198473.60", false},
	{"Loan term (months)", "The full original term. 20 years = 240 months.", "240", true},
	{"Starting rate (% per year)", "The yearly rate the loan started with.", "5.4028", false},
	{"Payments made so far", "How many monthly payments you already made. This marks \"today\" in the results.", "36", true},
}

type cellKind int

const (
	kindBase cellKind = iota
	kindRate
	kindExtra
)

// cellInfo describes the input at a position in the tab order.
type cellInfo struct {
	kind  cellKind
	row   int // index within its list
	col   int // 0 = month, 1 = value (list rows only)
	whole bool
	hint  string
}

func (m *Model) cellInfo(i int) cellInfo {
	if i < len(m.base) {
		f := baseFields[i]
		return cellInfo{kind: kindBase, row: i, whole: f.whole, hint: f.hint}
	}
	i -= len(m.base)
	info := cellInfo{kind: kindRate, row: i / 2, col: i % 2}
	if info.row >= len(m.rates) {
		info.kind = kindExtra
		info.row -= len(m.rates)
	}
	info.whole = info.col == 0
	switch {
	case info.kind == kindRate && info.col == 0:
		info.hint = "The payment number from which the new rate applies. Month 25 = from your 25th payment on."
	case info.kind == kindRate:
		info.hint = "The new yearly rate. Press x to remove this rate change."
	case info.col == 0:
		info.hint = "Month 36 = paid together with your 36th payment. Then: a = lower my payment, b = finish sooner."
	default:
		info.hint = "The one-time amount you pay on top. Then: a = lower my payment, b = finish sooner. x removes it."
	}
	return info
}

func sectionLine(title, key string) string {
	gap := formInner - lipgloss.Width(title) - lipgloss.Width(key)
	if gap < 1 {
		gap = 1
	}
	return sectionStyle.Render(title) + strings.Repeat(" ", gap) + dimStyle.Render(key)
}

// pairLine renders one rate change or extra payment row.
func (m Model) pairLine(p pair, first int, monthLabel, valueLabel string) string {
	marker := "  "
	lab := lipgloss.NewStyle()
	if m.focus == first || m.focus == first+1 {
		marker = "> "
		lab = lab.Bold(true).Foreground(accent)
	}
	return lab.Render(marker+monthLabel) +
		lipgloss.NewStyle().Width(monthWidth+2).Render(p.month.View()) +
		lab.Width(12).Render(valueLabel) +
		p.value.View()
}

// extraLine renders one extra payment row with its A / B choice.
func (m Model) extraLine(p pair, first int) string {
	marker := "  "
	lab := lipgloss.NewStyle()
	if m.focus == first || m.focus == first+1 {
		marker = "> "
		lab = lab.Bold(true).Foreground(accent)
	}
	choice := sectionStyle.Render("A lower")
	if p.sooner {
		choice = goodStyle.Render("B sooner")
	}
	return lab.Render(marker+"month ") +
		lipgloss.NewStyle().Width(monthWidth+2).Render(p.month.View()) +
		lab.Render("amount ") +
		lipgloss.NewStyle().Width(inputWidth+2).Render(p.value.View()) +
		choice
}

func (m Model) renderForm() string {
	var lines []string
	focusLine := 0

	lines = append(lines, sectionStyle.Render("YOUR LOAN"))
	for i, f := range baseFields {
		label := lipgloss.NewStyle().Width(labelWidth)
		marker := "  "
		if i == m.focus {
			label = label.Bold(true).Foreground(accent)
			marker = "> "
			focusLine = len(lines)
		}
		lines = append(lines, label.Render(marker+f.label)+m.base[i].View())
	}

	cell := len(m.base)
	lines = append(lines, "", sectionLine("RATE CHANGES", "r = add   x = remove"))
	if len(m.rates) == 0 {
		lines = append(lines, dimStyle.Render("  none - press r to add one"))
	}
	for _, p := range m.rates {
		if m.focus == cell || m.focus == cell+1 {
			focusLine = len(lines)
		}
		lines = append(lines, m.pairLine(p, cell, "from month ", "new rate %"))
		cell += 2
	}

	lines = append(lines, "", sectionLine("EXTRA PAYMENTS", "p add  x remove  a/b option"))
	if len(m.extras) == 0 {
		lines = append(lines, dimStyle.Render("  none - press p to add one"))
	}
	for _, p := range m.extras {
		if m.focus == cell || m.focus == cell+1 {
			focusLine = len(lines)
		}
		lines = append(lines, m.extraLine(p, cell))
		cell += 2
	}

	// Long lists: show only the part around the cursor.
	if rows := m.formRows; len(lines) > rows {
		start := focusLine - rows/2
		if start > len(lines)-rows {
			start = len(lines) - rows
		}
		if start < 0 {
			start = 0
		}
		lines = lines[start : start+rows]
	}

	hint := dimStyle.Width(formInner).Height(hintRows).Render(m.cellInfo(m.focus).hint)
	return formStyle.Render(strings.Join(lines, "\n") + "\n\n" + hint)
}
