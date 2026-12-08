// Package ui is the terminal interface: a form on the left, live results on the right.
package ui

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"loancalc/internal/loan"
)

const (
	labelWidth   = 32
	inputWidth   = 12
	monthWidth   = 5
	formInner    = labelWidth + inputWidth
	formWidth    = formInner + 6 // text + padding + border
	resultsWidth = 70
	wideLayout   = formWidth + 2 + resultsWidth
	hintRows     = 3
)

// pair is one editable list row: a month and a value (rate or amount).
type pair struct {
	month  textinput.Model
	value  textinput.Model
	sooner bool // extra payments only: option B (finish sooner) instead of A (lower payment)
}

// Model is the bubbletea model for the whole screen.
type Model struct {
	base   []textinput.Model // amount, term, starting rate, payments made
	rates  []pair
	extras []pair
	focus  int // index into cells()

	vp       viewport.Model
	width    int
	height   int
	wide     bool
	formRows int // form lines that fit on screen

	in     loan.Input
	res    *loan.Result
	errMsg string

	monthly bool // month-by-month table instead of the summary
	option  int  // scenario shown in that table, index into optionNames

	path   string // settings file
	status string // result of the last save or load, shown until the next key
}

func newInput(value string, width int) textinput.Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.CharLimit = width
	ti.Width = width
	ti.SetValue(value)
	return ti
}

func newPair(month, value string) pair {
	return pair{month: newInput(month, monthWidth), value: newInput(value, inputWidth)}
}

// New builds the model with example values filled in.
func New() Model {
	m := Model{width: wideLayout, height: 45}
	for _, f := range baseFields {
		m.base = append(m.base, newInput(f.value, inputWidth))
	}
	m.rates = []pair{newPair("33", "4.9928")}
	m.extras = []pair{newPair("36", "10000")}
	m.base[0].Focus()
	m.vp = viewport.New(resultsWidth, 20)
	m.recalc()
	m.layout()
	return m
}

func (m Model) Init() tea.Cmd { return textinput.Blink }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		return m, nil

	case tea.KeyMsg:
		m.status = ""
		switch msg.String() {
		case "ctrl+c", "esc", "q":
			return m, tea.Quit
		case "s":
			m.save()
			return m, nil
		case "l":
			if err := m.load(); os.IsNotExist(err) {
				m.status = "Nothing saved yet - press s to save."
			} else if err != nil {
				m.status = "Could not load: " + err.Error()
			} else {
				m.status = "Loaded " + m.path
			}
			return m, nil
		case "tab", "down", "enter":
			return m, m.setFocus(m.focus + 1)
		case "shift+tab", "up":
			return m, m.setFocus(m.focus - 1)
		case "k", "shift+up":
			m.vp.SetYOffset(m.vp.YOffset - 1)
			return m, nil
		case "j", "shift+down":
			m.vp.SetYOffset(m.vp.YOffset + 1)
			return m, nil
		case "pgup":
			m.vp.SetYOffset(m.vp.YOffset - m.vp.Height/2)
			return m, nil
		case "pgdown":
			m.vp.SetYOffset(m.vp.YOffset + m.vp.Height/2)
			return m, nil
		case "g":
			m.vp.GotoTop()
			return m, nil
		case "G":
			m.vp.GotoBottom()
			return m, nil
		case "+", "=":
			m.nudge(1)
			return m, nil
		case "-":
			m.nudge(-1)
			return m, nil
		case "r":
			return m, m.addRate()
		case "p":
			return m, m.addExtra()
		case "x":
			return m, m.removeRow()
		case "a":
			m.setOption(func(bool) bool { return false })
			return m, nil
		case "b":
			m.setOption(func(bool) bool { return true })
			return m, nil
		case " ":
			m.setOption(func(sooner bool) bool { return !sooner })
			return m, nil
		case "m":
			m.toggleMonthly()
			return m, nil
		case "o":
			if m.showMonthly() {
				m.option = (m.option + 1) % len(optionNames)
				m.layout()
			}
			return m, nil
		}
		if msg.Type == tea.KeyRunes && !numeric(msg.Runes, m.cellInfo(m.focus).whole) {
			return m, nil
		}
	}

	var cmd tea.Cmd
	cell := m.cells()[m.focus]
	before := cell.Value()
	*cell, cmd = cell.Update(msg)
	if cell.Value() != before {
		m.refresh()
	}
	return m, cmd
}

// cells lists every input in tab order.
func (m *Model) cells() []*textinput.Model {
	var c []*textinput.Model
	for i := range m.base {
		c = append(c, &m.base[i])
	}
	for i := range m.rates {
		c = append(c, &m.rates[i].month, &m.rates[i].value)
	}
	for i := range m.extras {
		c = append(c, &m.extras[i].month, &m.extras[i].value)
	}
	return c
}

func (m *Model) setFocus(i int) tea.Cmd {
	cells := m.cells()
	for _, c := range cells {
		c.Blur()
	}
	m.focus = (i + len(cells)) % len(cells)
	cells[m.focus].CursorEnd()
	return cells[m.focus].Focus()
}

// intOf reads a whole number from an input, 0 when it is not one.
func intOf(ti textinput.Model) int {
	n, _ := strconv.Atoi(strings.TrimSpace(ti.Value()))
	return n
}

// nextMonth suggests a month for a new row: a year after the last row,
// or the next payment when the list is empty.
func (m *Model) nextMonth(rows []pair, min int) string {
	month := intOf(m.base[3]) + 1
	if len(rows) > 0 {
		month = intOf(rows[len(rows)-1].month) + 12
	}
	if term := intOf(m.base[1]); term > 0 && month > term {
		month = term
	}
	if month < min {
		month = min
	}
	return strconv.Itoa(month)
}

func (m *Model) addRate() tea.Cmd {
	rate := m.base[2].Value()
	if len(m.rates) > 0 {
		rate = m.rates[len(m.rates)-1].value.Value()
	}
	m.rates = append(m.rates, newPair(m.nextMonth(m.rates, 2), rate))
	cmd := m.setFocus(len(m.base) + 2*len(m.rates) - 1) // the new rate value
	m.refresh()
	return cmd
}

func (m *Model) addExtra() tea.Cmd {
	amount := "1000"
	if len(m.extras) > 0 {
		amount = m.extras[len(m.extras)-1].value.Value()
	}
	row := newPair(m.nextMonth(m.extras, 1), amount)
	if len(m.extras) > 0 {
		row.sooner = m.extras[len(m.extras)-1].sooner
	}
	m.extras = append(m.extras, row)
	cmd := m.setFocus(len(m.cells()) - 1) // the new amount
	m.refresh()
	return cmd
}

// setOption changes option A / B of the extra payment under the cursor.
func (m *Model) setOption(choose func(sooner bool) bool) {
	info := m.cellInfo(m.focus)
	if info.kind != kindExtra {
		return
	}
	row := &m.extras[info.row]
	if next := choose(row.sooner); next != row.sooner {
		row.sooner = next
		m.refresh()
	}
}

// removeRow deletes the rate change or extra payment under the cursor.
func (m *Model) removeRow() tea.Cmd {
	info := m.cellInfo(m.focus)
	switch info.kind {
	case kindRate:
		m.rates = append(m.rates[:info.row], m.rates[info.row+1:]...)
	case kindExtra:
		m.extras = append(m.extras[:info.row], m.extras[info.row+1:]...)
	default:
		return nil
	}
	focus := m.focus - info.col // first cell of the row that moved up
	if n := len(m.cells()); focus >= n {
		focus = n - 1
	}
	cmd := m.setFocus(focus)
	m.refresh()
	return cmd
}

// nudge raises (dir 1) or lowers (dir -1) the value under the cursor by one step:
// 1 for months, 0.0001 for rates, 100 for money. It never goes below zero.
func (m *Model) nudge(dir float64) {
	info := m.cellInfo(m.focus)
	cell := m.cells()[m.focus]
	v, err := parse(*cell, "")
	if err != nil {
		return
	}
	step, decimals := 100.0, 0
	switch {
	case info.whole:
		step = 1
	case info.kind == kindBase && info.row == 2, info.kind == kindRate:
		step, decimals = 0.0001, 4
	}
	// Keep the decimals that were typed: 198473.60 stays a two-decimal amount.
	raw := strings.ReplaceAll(strings.TrimSpace(cell.Value()), ",", ".")
	if i := strings.IndexByte(raw, '.'); i >= 0 && !info.whole && len(raw)-i-1 > decimals {
		decimals = len(raw) - i - 1
	}
	cell.SetValue(strconv.FormatFloat(math.Max(0, v+dir*step), 'f', decimals, 64))
	cell.CursorEnd()
	m.refresh()
}

// numeric reports whether typed characters are allowed in a number field.
func numeric(runes []rune, whole bool) bool {
	for _, r := range runes {
		switch {
		case r >= '0' && r <= '9':
		case !whole && (r == '.' || r == ','):
		default:
			return false
		}
	}
	return true
}

func (m *Model) refresh() {
	m.recalc()
	m.layout()
}

// layout sizes the form and the results pane for the current terminal.
func (m *Model) layout() {
	m.wide = m.width >= wideLayout
	const chrome = 3                // title, blank line, help line
	const formChrome = 3 + hintRows // border, blank line, hint
	if m.wide {
		m.formRows = m.height - chrome - formChrome
		m.vp.Width = m.width - formWidth - 2
	} else {
		m.formRows = m.height/2 - formChrome
		m.vp.Width = m.width
	}
	if m.formRows < 4 {
		m.formRows = 4
	}
	if m.wide {
		m.vp.Height = m.height - chrome
	} else {
		m.vp.Height = m.height - chrome - lipgloss.Height(m.renderForm())
	}
	content := m.renderResults()
	if m.showMonthly() {
		m.vp.Height -= lipgloss.Height(m.monthlyHead())
		content, _ = m.renderMonthly()
	}
	if m.vp.Height < 3 {
		m.vp.Height = 3
	}
	m.vp.SetContent(content)
}

func parse(ti textinput.Model, label string) (float64, error) {
	raw := strings.ReplaceAll(strings.TrimSpace(ti.Value()), ",", ".")
	if raw == "" {
		return 0, fmt.Errorf("%s: please enter a value.", label)
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: \"%s\" is not a number.", label, raw)
	}
	return v, nil
}

// recalc reads the form and recomputes the results.
func (m *Model) recalc() {
	m.res, m.errMsg = nil, ""
	in, err := m.readForm()
	if err == nil {
		m.in = in
		m.res, err = loan.Compute(in)
	}
	if err != nil {
		m.errMsg = err.Error()
	}
}

func (m *Model) readForm() (loan.Input, error) {
	var in loan.Input
	vals := make([]float64, len(m.base))
	for i, f := range baseFields {
		v, err := parse(m.base[i], f.label)
		if err != nil {
			return in, err
		}
		vals[i] = v
	}
	in.Principal, in.TermMonths, in.Rate, in.MonthsPaid = vals[0], int(vals[1]), vals[2], int(vals[3])

	for i, p := range m.rates {
		month, err := parse(p.month, fmt.Sprintf("Rate change %d, month", i+1))
		if err != nil {
			return in, err
		}
		rate, err := parse(p.value, fmt.Sprintf("Rate change %d, rate", i+1))
		if err != nil {
			return in, err
		}
		in.RateChanges = append(in.RateChanges, loan.RateChange{Month: int(month), Rate: rate})
	}
	for i, p := range m.extras {
		month, err := parse(p.month, fmt.Sprintf("Extra payment %d, month", i+1))
		if err != nil {
			return in, err
		}
		amount, err := parse(p.value, fmt.Sprintf("Extra payment %d, amount", i+1))
		if err != nil {
			return in, err
		}
		in.Extras = append(in.Extras, loan.ExtraPayment{Month: int(month), Amount: amount, Sooner: p.sooner})
	}
	return in, nil
}
