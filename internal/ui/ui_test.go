package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// testModel is a screen with fixed values, independent of the defaults in New:
// 100,000 over 240 months at 6.5%, 5.2% from month 25, 10,000 extra in month 36.
func testModel(width, height int) tea.Model {
	m := New()
	for i, v := range []string{"100000", "240", "6.5", "36"} {
		m.base[i].SetValue(v)
	}
	m.rates = []pair{newPair("25", "5.2")}
	m.extras = []pair{newPair("36", "10000")}
	m.setFocus(0)
	m.refresh()
	tm, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return tm
}

func press(m tea.Model, keys ...string) tea.Model {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case "backspace":
			msg = tea.KeyMsg{Type: tea.KeyBackspace}
		case "pgdown":
			msg = tea.KeyMsg{Type: tea.KeyPgDown}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		m, _ = m.Update(msg)
	}
	return m
}

func TestNewStartsWithValidResults(t *testing.T) {
	if m := New(); m.res == nil {
		t.Errorf("default values do not calculate: %s", m.errMsg)
	}
}

func TestViewShowsResults(t *testing.T) {
	m := testModel(130, 70)
	out := m.View()
	t.Log("\n" + out)
	for _, want := range []string{"INTEREST SAVED", "5,083.18", "12,511.75", "YOUR PLAN, STEP BY STEP",
		"extra 10,000.00 (A lower)", "602.74", "paid off", "<- today"} {
		if !strings.Contains(out, want) {
			t.Errorf("view is missing %q", want)
		}
	}
}

func TestNarrowTerminalStacks(t *testing.T) {
	if out := testModel(80, 40).View(); !strings.Contains(out, "WHOLE LOAN") {
		t.Errorf("stacked view is missing results:\n%s", out)
	}
}

func TestTypingUpdatesAndRejectsLetters(t *testing.T) {
	m := testModel(130, 40)
	before := m.(Model).res.Base.Interest

	m = press(m, "c", "z", "?") // ignored
	if got := m.(Model).base[0].Value(); got != "100000" {
		t.Fatalf("letters were accepted: %q", got)
	}
	m = press(m, "0") // 100000 -> 1000000
	if after := m.(Model).res.Base.Interest; after <= before {
		t.Errorf("interest did not update: %.2f -> %.2f", before, after)
	}
}

func TestBadInputShowsMessage(t *testing.T) {
	m := press(testModel(130, 40), "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	mm := m.(Model)
	if mm.res != nil || !strings.Contains(mm.errMsg, "Loan amount") {
		t.Errorf("expected a loan amount error, got %q", mm.errMsg)
	}
}

func TestAddAndRemoveRows(t *testing.T) {
	m := press(testModel(130, 30), "r", "r", "p", "p", "p")
	mm := m.(Model)
	if len(mm.rates) != 3 || len(mm.extras) != 4 {
		t.Fatalf("rows after adding: %d rates, %d extras", len(mm.rates), len(mm.extras))
	}
	if got := mm.rates[2].month.Value(); got != "49" {
		t.Errorf("third rate change month = %q, want 49", got)
	}
	if got := mm.extras[3].month.Value(); got != "72" {
		t.Errorf("fourth extra payment month = %q, want 72", got)
	}
	if mm.res == nil || len(mm.in.Extras) != 4 || len(mm.in.RateChanges) != 3 {
		t.Fatalf("new rows not in the calculation: %q", mm.errMsg)
	}
	if mm.focus != len(mm.cells())-1 {
		t.Errorf("focus %d is not on the new row", mm.focus)
	}

	// Cursor is on the last extra payment: remove all four, then x does nothing more there.
	m = press(m, "x", "x", "x", "x")
	mm = m.(Model)
	if len(mm.extras) != 0 || len(mm.rates) != 3 || mm.res == nil {
		t.Fatalf("after removing extras: %d rates, %d extras, err %q", len(mm.rates), len(mm.extras), mm.errMsg)
	}
	if mm.res.Plan.Interest != mm.res.Base.Interest {
		t.Error("no extra payments left, but the plan still differs")
	}
	// Cursor fell back onto the last rate change: remove those too.
	m = press(m, "x", "x", "x", "x", "x")
	mm = m.(Model)
	if len(mm.rates) != 0 || mm.res == nil || mm.focus != len(mm.base)-1 {
		t.Errorf("after removing rates: %d rates, focus %d, err %q", len(mm.rates), mm.focus, mm.errMsg)
	}
	if !strings.Contains(m.View(), "none - press r") {
		t.Error("empty list hint missing")
	}
}

func TestChooseOptionPerExtraPayment(t *testing.T) {
	m := testModel(130, 70)
	plan := func() (months int, interest float64) {
		r := m.(Model).res
		return r.Plan.Months, r.Plan.Interest
	}

	m = press(m, "b") // cursor is on the loan amount: nothing to choose
	if months, _ := plan(); months != 240 || m.(Model).extras[0].sooner {
		t.Fatal("b changed an option while the cursor was not on an extra payment")
	}

	m = press(m, "p") // second extra payment, month 48, cursor on it
	m = press(m, "b")
	mm := m.(Model)
	if mm.extras[0].sooner || !mm.extras[1].sooner {
		t.Fatalf("choices = %v / %v, want A / B", mm.extras[0].sooner, mm.extras[1].sooner)
	}
	months, interest := plan()
	r := mm.res
	if months >= 240 || !(r.ShorterTerm.Interest < interest && interest < r.LowerPayment.Interest) {
		t.Errorf("mixed plan: %d months, interest %.2f (all A %.2f, all B %.2f)",
			months, interest, r.LowerPayment.Interest, r.ShorterTerm.Interest)
	}
	out := m.View()
	t.Log("\n" + out)
	for _, want := range []string{"A lower", "B sooner", "extra 10,000.00 (A lower)", "extra 10,000.00 (B sooner)"} {
		if !strings.Contains(out, want) {
			t.Errorf("view is missing %q", want)
		}
	}

	m = press(m, "p") // a new row copies the choice of the last one
	if !m.(Model).extras[2].sooner {
		t.Error("new extra payment did not copy option B")
	}
	m = press(m, "x", "a") // back on the second row
	if months, _ := plan(); months != 240 || m.(Model).extras[1].sooner {
		t.Errorf("a did not switch back to lower payment: %d months", months)
	}
	m = press(m, " ")
	if !m.(Model).extras[1].sooner {
		t.Error("space did not toggle the option")
	}
}

func TestMonthlyView(t *testing.T) {
	m := press(testModel(130, 30), "m")
	out := m.View()
	t.Log("\n" + out)
	// Opens on the plan (option A here), scrolled to today (payment 36).
	for _, want := range []string{"EVERY MONTHLY PAYMENT", "today: 36 payments made", "602.74"} {
		if !strings.Contains(out, want) {
			t.Errorf("monthly view is missing %q", want)
		}
	}
	mm := m.(Model)
	if rows := strings.Count(mm.vp.View(), "\n") + 1; rows+4 != 27 {
		t.Errorf("table height %d does not leave room for its heading", rows)
	}
	content, _ := mm.renderMonthly()
	if n := strings.Count(content, "5.20%"); n != 216 {
		t.Errorf("plan lists %d months at 5.20%%, want 216", n)
	}

	m = press(m, "o", "o", "o") // all B
	content, _ = m.(Model).renderMonthly()
	if !strings.Contains(content, "Paid off after 17y 3m") {
		t.Error("all-B table does not end early")
	}
	m = press(m, "o", "m") // wraps around to the plan, then back to the summary
	if out := m.View(); m.(Model).option != 0 || !strings.Contains(out, "WHOLE LOAN") || strings.Contains(out, "EVERY MONTHLY PAYMENT") {
		t.Error("o / m did not return to the plan summary")
	}
}

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "settings.json")
	m := NewFromFile(path) // no file yet: example values
	if m.res == nil || m.status != "" {
		t.Fatalf("missing file: status %q, err %q", m.status, m.errMsg)
	}
	var tm tea.Model = m
	tm = press(tm, "l")
	if got := tm.(Model).status; !strings.Contains(got, "Nothing saved") {
		t.Errorf("load without a file: status %q", got)
	}

	tm = press(tm, "0", "p", "b", "r", "s") // amount x10, extra payment with option B, rate change
	saved := tm.(Model)
	if !strings.Contains(saved.status, "Saved to") || !strings.Contains(tm.View(), "Saved to") {
		t.Fatalf("save: status %q", saved.status)
	}

	tm = press(tm, "x", "x", "x", "l") // remove rows, then load them back
	for name, got := range map[string]Model{"reloaded": tm.(Model), "restarted": NewFromFile(path)} {
		if got.res == nil || got.base[0].Value() != saved.base[0].Value() ||
			len(got.rates) != 2 || len(got.extras) != 2 || !got.extras[1].sooner || got.extras[0].sooner {
			t.Errorf("%s: amount %q, %d rates, %d extras, err %q",
				name, got.base[0].Value(), len(got.rates), len(got.extras), got.errMsg)
		}
		if got.res != nil && got.res.Plan.Interest != saved.res.Plan.Interest {
			t.Errorf("%s: plan interest %.2f, want %.2f", name, got.res.Plan.Interest, saved.res.Plan.Interest)
		}
	}

	os.WriteFile(path, []byte("{broken"), 0o644)
	if bad := NewFromFile(path); bad.res == nil || !strings.Contains(bad.status, "Could not read") {
		t.Errorf("broken file: status %q", bad.status)
	}
}

func TestPlusMinusSteps(t *testing.T) {
	m := testModel(130, 40)
	cell := func() string { mm := m.(Model); return mm.cells()[mm.focus].Value() }
	step := func(keys []string, want string) {
		t.Helper()
		m = press(m, keys...)
		if got := cell(); got != want {
			t.Errorf("after %v: %q, want %q", keys, got, want)
		}
	}
	step([]string{"+"}, "100100")             // loan amount: 100
	step([]string{"tab", "+", "+"}, "242")    // term: 1
	step([]string{"tab", "+"}, "6.5001")      // starting rate: 0.0001
	step([]string{"-", "-"}, "6.4999")        //
	step([]string{"tab", "-"}, "35")          // payments made
	step([]string{"tab", "+"}, "26")          // rate change month
	step([]string{"tab", "-"}, "5.1999")      // rate change rate
	step([]string{"tab", "tab", "-"}, "9900") // extra payment amount
	if mm := m.(Model); mm.res == nil || mm.in.TermMonths != 242 || mm.in.RateChanges[0].Month != 26 {
		t.Errorf("steps not in the calculation: %q", mm.errMsg)
	}

	mm := m.(Model)
	mm.extras[0].month.SetValue("1")
	mm.setFocus(len(mm.cells()) - 2)
	m = mm
	step([]string{"-", "-"}, "0") // never below zero
}

func TestLineScrolling(t *testing.T) {
	m := testModel(130, 30)
	offset := func() int { return m.(Model).vp.YOffset }

	m = press(m, "j", "j", "j")
	if offset() != 3 {
		t.Errorf("after j j j: offset %d, want 3", offset())
	}
	m = press(m, "k")
	if offset() != 2 {
		t.Errorf("after k: offset %d, want 2", offset())
	}
	m = press(m, "pgdown")
	if want := 2 + m.(Model).vp.Height/2; offset() != want {
		t.Errorf("after pgdn: offset %d, want %d", offset(), want)
	}
	m = press(m, "g", "k")
	if offset() != 0 {
		t.Errorf("scrolled above the top: offset %d", offset())
	}
	if got := m.(Model).base[0].Value(); got != "100000" {
		t.Errorf("scroll keys changed the form: %q", got)
	}
}
