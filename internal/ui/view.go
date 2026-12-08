package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"loancalc/internal/loan"
)

var (
	accent = lipgloss.Color("39")
	green  = lipgloss.Color("42")
	red    = lipgloss.Color("203")
	yellow = lipgloss.Color("214")
	grey   = lipgloss.Color("245")

	titleStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Background(accent).Padding(0, 1)
	sectionStyle = lipgloss.NewStyle().Bold(true).Foreground(accent)
	dimStyle     = lipgloss.NewStyle().Foreground(grey)
	boldStyle    = lipgloss.NewStyle().Bold(true)
	goodStyle    = lipgloss.NewStyle().Bold(true).Foreground(green)
	badStyle     = lipgloss.NewStyle().Bold(true).Foreground(red)
	warnStyle    = lipgloss.NewStyle().Foreground(yellow)
	formStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(grey).Padding(0, 2)

	labelCol = lipgloss.NewStyle().Width(22)
	valueCol = lipgloss.NewStyle().Width(12).Align(lipgloss.Right)
	wrapped  = lipgloss.NewStyle().Width(resultsWidth - 2)
)

const barWidth = 30

func (m Model) View() string {
	title := titleStyle.Render("LOAN CALCULATOR")
	if m.status != "" {
		title += warnStyle.Render("  " + m.status)
	} else {
		title += dimStyle.Render("  what do rate changes and extra payments do to your loan?")
	}

	results := m.vp.View()
	if m.showMonthly() {
		results = m.monthlyHead() + "\n" + results
	}
	var body string
	if m.wide {
		body = lipgloss.JoinHorizontal(lipgloss.Top, m.renderForm(), "  ", results)
	} else {
		body = lipgloss.JoinVertical(lipgloss.Left, m.renderForm(), results)
	}

	help := "tab ↑ ↓ move · r rate · p extra · +/- change · x remove · m monthly · s save · l load · j k scroll · q quit"
	if m.vp.TotalLineCount() > m.vp.Height {
		help += fmt.Sprintf(" · %.0f%%", m.vp.ScrollPercent()*100)
	}
	return title + "\n\n" + body + "\n" + dimStyle.Render(help)
}

// row renders one line of a comparison table. The label never wraps.
func row(label string, cells ...string) string {
	out := fmt.Sprintf("%-22s", label)
	for _, c := range cells {
		out += valueCol.Render(c)
	}
	return out + "\n"
}

// wideRow is a row with a long label and fewer value columns.
func wideRow(label string, cells ...string) string {
	out := fmt.Sprintf("%-34s", label)
	for _, c := range cells {
		out += valueCol.Render(c)
	}
	return out + "\n"
}

func dimRow(line string) string {
	return dimStyle.Render(strings.TrimSuffix(line, "\n")) + "\n"
}

// columnHeads is the heading of the four-scenario tables.
func columnHeads(label string) string {
	return dimRow(row("", "No extra", "YOUR", "All A:", "All B:")) +
		dimRow(row(label, "payments", "PLAN", "lower", "sooner"))
}

func money(v float64) string { return loan.FormatMoney(v) }

// mine marks a value of the "your plan" column.
func mine(s string) string { return boldStyle.Render(s) }

// amount renders a sum of money, or "-" when it is zero.
func amount(v float64) string {
	if v < 0.005 {
		return "-"
	}
	return money(v)
}

func saved(v float64) string {
	if v < 0.005 {
		return "-"
	}
	return goodStyle.Render(money(v))
}

func sooner(months int) string {
	if months <= 0 {
		return "-"
	}
	return goodStyle.Render(loan.FormatDuration(months))
}

func perUnit(savedInterest, extra float64) string {
	if extra <= 0 {
		return "-"
	}
	return fmt.Sprintf("%.2f", savedInterest/extra)
}

func owedOrDone(v float64) string {
	if v == 0 {
		return goodStyle.Render("paid off")
	}
	return money(v)
}

func paymentOrDone(s loan.Scenario, month int) string {
	if p, ok := s.PaymentIn(month); ok {
		return money(p)
	}
	return goodStyle.Render("paid off")
}

// each applies f to the four scenarios in column order.
func each(r *loan.Result, f func(loan.Scenario) string) []string {
	return []string{f(r.Base), mine(f(r.Plan)), f(r.LowerPayment), f(r.ShorterTerm)}
}

func (m Model) renderResults() string {
	if m.res == nil {
		return "\n" + badStyle.Width(resultsWidth-2).Render("! "+m.errMsg) + "\n\n" +
			dimStyle.Render("Fix the value in the form. Results come back as soon as the numbers make sense.")
	}
	r, in := m.res, m.in
	base, plan := r.Base, r.Plan
	var s strings.Builder

	for _, n := range r.Notes {
		s.WriteString(warnStyle.Width(resultsWidth-2).Render("! "+n) + "\n")
	}
	if len(r.Notes) > 0 {
		s.WriteString("\n")
	}

	// --- Whole loan ---
	s.WriteString(sectionStyle.Render("WHOLE LOAN, START TO FINISH") + "\n")
	s.WriteString(columnHeads(""))
	s.WriteString(row("Total interest", each(r, func(x loan.Scenario) string { return money(x.Interest) })...))
	s.WriteString(row("INTEREST SAVED", each(r, func(x loan.Scenario) string { return saved(base.Interest - x.Interest) })...))
	s.WriteString(row("Loan runs for", each(r, func(x loan.Scenario) string { return loan.FormatDuration(x.Months) })...))
	s.WriteString(row("Finished sooner by", each(r, func(x loan.Scenario) string { return sooner(base.Months - x.Months) })...))
	s.WriteString(row("Extra payments made", each(r, func(x loan.Scenario) string { return amount(x.Extra) })...))
	s.WriteString(row("Saved per 1.00 extra", each(r, func(x loan.Scenario) string { return perUnit(base.Interest-x.Interest, x.Extra) })...))

	if base.Interest > 0 {
		s.WriteString("\n" + dimStyle.Render("Total interest") + "\n")
		s.WriteString(bar("No extra", base.Interest, base.Interest, grey))
		s.WriteString(bar("YOUR PLAN", plan.Interest, base.Interest, yellow))
		s.WriteString(bar("All A", r.LowerPayment.Interest, base.Interest, accent))
		s.WriteString(bar("All B", r.ShorterTerm.Interest, base.Interest, green))
	}

	if plan.Extra > 0 {
		text := fmt.Sprintf("Your plan: you pay %s less interest", money(base.Interest-plan.Interest))
		if d := base.Months - plan.Months; d > 0 {
			text += fmt.Sprintf(" and the loan ends %s sooner", loan.FormatDuration(d))
		}
		text += "."
		if plan.Months >= 2 && base.Months >= 2 {
			text += fmt.Sprintf(" In the end your monthly payment is %s instead of %s.",
				money(plan.Rows[plan.Months-2].Payment), money(base.Rows[base.Months-2].Payment))
		}
		s.WriteString("\n" + wrapped.Render(text) + "\n")
		s.WriteString(dimStyle.Width(resultsWidth-2).Render(
			"A = lower payment: the bank lowers your monthly payment, the end date stays. "+
				"B = finish sooner: your monthly payment stays, the loan ends earlier. "+
				"Choose per extra payment with a / b in the form.") + "\n")
	}

	// --- Today ---
	title := fmt.Sprintf("TODAY - AFTER %d PAYMENTS", in.MonthsPaid)
	if in.MonthsPaid == 0 {
		title = "TODAY - BEFORE THE FIRST PAYMENT"
	}
	at := func(x loan.Scenario) loan.Snapshot { return x.At(in.MonthsPaid) }
	s.WriteString("\n" + sectionStyle.Render(title) + "\n")
	s.WriteString(columnHeads(""))
	s.WriteString(row("Still owed", each(r, func(x loan.Scenario) string { return owedOrDone(at(x).Owed) })...))
	s.WriteString(row("Next monthly payment", each(r, func(x loan.Scenario) string { return paymentOrDone(x, in.MonthsPaid+1) })...))
	s.WriteString(row("Interest paid so far", each(r, func(x loan.Scenario) string { return money(at(x).InterestPaid) })...))
	s.WriteString(row("Interest still to pay", each(r, func(x loan.Scenario) string { return money(at(x).InterestLeft) })...))

	// --- Payment timeline ---
	s.WriteString("\n" + sectionStyle.Render("YOUR PLAN, STEP BY STEP") + "\n")
	s.WriteString(dimRow(wideRow("", "No extra:", "YOUR PLAN:", "YOUR PLAN:")))
	s.WriteString(dimRow(wideRow("From month", "payment", "payment", "loan runs")))
	for _, e := range timeline(in, plan) {
		ends := goodStyle.Render("paid off")
		if e.month <= plan.Months {
			ends = loan.FormatDuration(plan.Rows[e.month-1].End)
		}
		s.WriteString(wideRow(fmt.Sprintf("%4d  %s", e.month, e.why),
			paymentOrDone(base, e.month), mine(paymentOrDone(plan, e.month)), mine(ends)))
	}

	// --- Rate changes ---
	if len(in.RateChanges) > 0 {
		s.WriteString("\n" + sectionStyle.Render("WHAT THE RATE CHANGES DID") + dimStyle.Render("  (no extra payments)") + "\n")
		s.WriteString(wideRow(fmt.Sprintf("Interest if always %.2f%%", in.Rate), money(r.InterestAtStartRate)))
		s.WriteString(wideRow("Interest with rate changes", money(base.Interest)))
		if diff := r.InterestAtStartRate - base.Interest; diff >= 0 {
			s.WriteString(wideRow("Saved by rate changes", saved(diff)))
		} else {
			s.WriteString(wideRow("Extra cost of rate changes", badStyle.Render(money(-diff))))
		}
	}

	// --- Yearly balances ---
	s.WriteString("\n" + sectionStyle.Render("WHAT YOU STILL OWE, YEAR BY YEAR") + "\n")
	s.WriteString(columnHeads("From loan start"))
	for year := 1; year <= (base.Months+11)/12; year++ {
		label := fmt.Sprintf("after year %2d", year)
		if in.MonthsPaid > (year-1)*12 && in.MonthsPaid <= year*12 {
			label += " <- today"
		}
		s.WriteString(row(label, each(r, func(x loan.Scenario) string { return owedAfter(x, year) })...))
	}

	s.WriteString("\n" + dimStyle.Width(resultsWidth-2).Render(
		"Assumes equal monthly payments (annuity loan). At every rate change the bank recalculates the payment over the remaining term. "+
			"An extra payment is made together with that month's regular payment. "+
			"Early-repayment fees are not included - check them with your bank, and ask which option it offers."))
	return s.String()
}

type event struct {
	month int
	why   string
}

// timeline lists the months in which the plan's payment or end date can change.
func timeline(in loan.Input, plan loan.Scenario) []event {
	events := []event{{1, fmt.Sprintf("start, rate %.2f%%", in.Rate)}}
	rates := map[int]float64{}
	for _, rc := range in.RateChanges {
		rates[rc.Month] = rc.Rate
	}
	for month := 2; month <= in.TermMonths; month++ {
		if rate, ok := rates[month]; ok {
			events = append(events, event{month, fmt.Sprintf("rate %.2f%%", rate)})
		}
		// An extra payment in the month before takes effect from this month.
		if prev := month - 1; prev <= plan.Months && plan.Rows[prev-1].Extra > 0 {
			choice := "A lower"
			if plan.Rows[prev-1].Sooner {
				choice = "B sooner"
			}
			events = append(events, event{month, fmt.Sprintf("extra %s (%s)", money(plan.Rows[prev-1].Extra), choice)})
		}
	}
	return events
}

// owedAfter returns the balance at the end of the given year.
func owedAfter(s loan.Scenario, year int) string {
	if i := year * 12; i <= len(s.Rows) {
		return owedOrDone(s.Rows[i-1].Balance)
	}
	return goodStyle.Render("paid off")
}

func bar(label string, v, max float64, color lipgloss.Color) string {
	n := int(math.Round(v / max * barWidth))
	if n == 0 && v > 0 {
		n = 1
	}
	return fmt.Sprintf("%-10s", label) +
		lipgloss.NewStyle().Foreground(color).Render(strings.Repeat("█", n)) +
		" " + money(v) + "\n"
}
