package ui

import (
	"fmt"
	"strings"

	"loancalc/internal/loan"
)

var optionNames = []string{"YOUR PLAN", "No extra payments", "All A: lower", "All B: sooner"}

// Month, rate, payment, interest, principal, extra, owed after.
const monthlyCols = "%5s %7s %11s %11s %11s %11s %12s"

// showMonthly reports whether the month-by-month table is on screen.
func (m Model) showMonthly() bool { return m.monthly && m.res != nil }

func (m Model) scenario() loan.Scenario {
	switch m.option {
	case 0:
		return m.res.Plan
	case 1:
		return m.res.Base
	case 2:
		return m.res.LowerPayment
	}
	return m.res.ShorterTerm
}

// monthlyHead is the part of the monthly view that stays put while the table scrolls.
func (m Model) monthlyHead() string {
	var tabs []string
	for i, name := range optionNames {
		if i == m.option {
			tabs = append(tabs, titleStyle.Render(name))
		} else {
			tabs = append(tabs, dimStyle.Render(" "+name+" "))
		}
	}
	return sectionStyle.Render("EVERY MONTHLY PAYMENT") + dimStyle.Render("   o = switch view   m = back to summary") + "\n" +
		strings.Join(tabs, "") + "\n" +
		goodStyle.Render("green") + dimStyle.Render(" = extra payment (A lower payment, B finish sooner)   ") +
		sectionStyle.Render("blue") + dimStyle.Render(" = new rate") + "\n" +
		dimStyle.Render(fmt.Sprintf(monthlyCols, "Month", "Rate", "Payment", "Interest", "Principal", "Extra", "Owed after"))
}

// renderMonthly lists every payment of the chosen scenario.
// It also returns the line on which "today" sits, for scrolling there.
func (m Model) renderMonthly() (content string, todayLine int) {
	s := m.scenario()
	paid := m.in.MonthsPaid
	var lines []string
	var payments, principal float64

	today := func() {
		todayLine = len(lines)
		lines = append(lines, warnStyle.Render(fmt.Sprintf("  ----- today: %d payments made, %s still owed -----", paid, money(s.At(paid).Owed))))
	}
	if paid == 0 {
		today()
	}
	prevRate := m.in.Rate
	for i, r := range s.Rows {
		month := i + 1
		if i%12 == 0 {
			lines = append(lines, dimStyle.Render(fmt.Sprintf("  year %d", i/12+1)))
		}
		line := fmt.Sprintf(monthlyCols, fmt.Sprint(month), fmt.Sprintf("%.2f%%", r.Rate),
			money(r.Payment), money(r.Interest), money(r.Payment-r.Interest), amount(r.Extra), money(r.Balance))
		switch {
		case r.Extra > 0 && r.Sooner:
			line = goodStyle.Render(line + "  B")
		case r.Extra > 0:
			line = goodStyle.Render(line + "  A")
		case r.Rate != prevRate:
			line = sectionStyle.Render(line)
		case month <= paid:
			line = dimStyle.Render(line)
		}
		lines = append(lines, line)
		prevRate = r.Rate
		payments += r.Payment
		principal += r.Payment - r.Interest
		if month == paid {
			today()
		}
	}
	lines = append(lines, "", boldStyle.Render(fmt.Sprintf(monthlyCols, "Total", "",
		money(payments), money(s.Interest), money(principal), amount(s.Extra), "")))
	if s.Months < m.res.Base.Months {
		lines = append(lines, goodStyle.Render(fmt.Sprintf("  Paid off after %s - %s sooner than without extra payments.",
			loan.FormatDuration(s.Months), loan.FormatDuration(m.res.Base.Months-s.Months))))
	}
	return strings.Join(lines, "\n"), todayLine
}

// toggleMonthly switches between the summary and the monthly table.
func (m *Model) toggleMonthly() {
	m.monthly = !m.monthly
	m.layout()
	m.vp.GotoTop()
	if m.showMonthly() {
		if _, line := m.renderMonthly(); line > 3 {
			m.vp.SetYOffset(line - 3)
		}
	}
}
