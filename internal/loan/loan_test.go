package loan

import (
	"math"
	"testing"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestPayment(t *testing.T) {
	if got := Payment(100000, 6, 360); !near(got, 599.55, 0.01) {
		t.Errorf("Payment(100000, 6%%, 360) = %.2f, want 599.55", got)
	}
	if got := Payment(12000, 0, 12); !near(got, 1000, 1e-9) {
		t.Errorf("zero-rate payment = %.2f, want 1000", got)
	}
}

func sample() Input {
	return Input{
		Principal: 100000, TermMonths: 240, Rate: 6.5, MonthsPaid: 36,
		RateChanges: []RateChange{{Month: 25, Rate: 5.2}},
		Extras:      []ExtraPayment{{Month: 36, Amount: 10000}},
	}
}

func mustCompute(t *testing.T, in Input) *Result {
	t.Helper()
	r, err := Compute(in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestBaseScenario(t *testing.T) {
	r := mustCompute(t, sample())
	b := r.Base
	if b.Months != 240 || b.Rows[239].Balance != 0 {
		t.Fatalf("base: %d months, final balance %.2f", b.Months, b.Rows[239].Balance)
	}
	if !near(b.Rows[0].Payment, 745.57, 0.01) || !near(b.Rows[24].Payment, 676.68, 0.01) {
		t.Errorf("payments %.2f / %.2f, want 745.57 / 676.68", b.Rows[0].Payment, b.Rows[24].Payment)
	}
	if !near(b.Interest, 64056.20, 0.01) || !near(r.InterestAtStartRate, 78937.55, 0.01) {
		t.Errorf("interest %.2f, at start rate %.2f", b.Interest, r.InterestAtStartRate)
	}
	// Everything paid must equal principal plus interest.
	var paid float64
	for _, row := range b.Rows {
		paid += row.Payment
	}
	if !near(paid, 100000+b.Interest, 0.01) {
		t.Errorf("paid %.2f != principal + interest %.2f", paid, 100000+b.Interest)
	}
	snap := b.At(36)
	if !near(snap.Owed, 91520.67, 0.01) || !near(snap.InterestPaid, 17534.56, 0.01) {
		t.Errorf("snapshot: owed %.2f, interest paid %.2f", snap.Owed, snap.InterestPaid)
	}
}

func TestExtraPayment(t *testing.T) {
	r := mustCompute(t, sample())
	a, b := r.LowerPayment, r.ShorterTerm

	if a.Months != 240 || !near(a.Rows[36].Payment, 602.74, 0.01) {
		t.Errorf("option A: %d months, payment %.2f", a.Months, a.Rows[36].Payment)
	}
	if got := r.Base.Interest - a.Interest; !near(got, 5083.18, 0.01) {
		t.Errorf("option A saves %.2f, want 5083.18", got)
	}
	if b.Months != 207 || !near(b.Rows[36].Payment, 676.68, 0.01) {
		t.Errorf("option B: %d months, payment %.2f", b.Months, b.Rows[36].Payment)
	}
	if got := r.Base.Interest - b.Interest; !near(got, 12511.75, 0.01) {
		t.Errorf("option B saves %.2f, want 12511.75", got)
	}
	if last := b.Rows[b.Months-1]; last.Balance != 0 || last.Payment > 676.69 {
		t.Errorf("option B last row: %+v", last)
	}
	if a.Extra != 10000 || b.Extra != 10000 || len(r.Notes) != 0 {
		t.Errorf("extra used %.2f / %.2f, notes %v", a.Extra, b.Extra, r.Notes)
	}
}

func TestManyRatesAndExtras(t *testing.T) {
	in := sample()
	in.RateChanges = []RateChange{{61, 3.9}, {25, 5.2}, {121, 7.0}} // unsorted on purpose
	in.Extras = []ExtraPayment{{Month: 36, Amount: 10000}, {Month: 60, Amount: 5000}, {Month: 60, Amount: 2500}, {Month: 100, Amount: 8000}}
	r := mustCompute(t, in)

	for name, s := range map[string]Scenario{"base": r.Base, "A": r.LowerPayment, "B": r.ShorterTerm} {
		var paid float64
		for _, row := range s.Rows {
			paid += row.Payment + row.Extra
		}
		if !near(paid, 100000+s.Interest, 0.01) {
			t.Errorf("%s: paid %.2f != principal + interest %.2f", name, paid, 100000+s.Interest)
		}
		if s.Rows[s.Months-1].Balance != 0 {
			t.Errorf("%s: not repaid", name)
		}
		if s.Rows[60].Rate != 3.9 || s.Rows[120].Rate != 7.0 {
			t.Errorf("%s: wrong rates %.2f / %.2f", name, s.Rows[60].Rate, s.Rows[120].Rate)
		}
	}
	if r.LowerPayment.Rows[59].Extra != 7500 {
		t.Errorf("same-month extras not added up: %.2f", r.LowerPayment.Rows[59].Extra)
	}
	if r.LowerPayment.Months != 240 || r.ShorterTerm.Months >= 240 {
		t.Errorf("months A %d, B %d", r.LowerPayment.Months, r.ShorterTerm.Months)
	}
	if !(r.ShorterTerm.Interest < r.LowerPayment.Interest && r.LowerPayment.Interest < r.Base.Interest) {
		t.Errorf("interest order wrong: %.2f %.2f %.2f", r.Base.Interest, r.LowerPayment.Interest, r.ShorterTerm.Interest)
	}
}

func TestChoicePerExtraPayment(t *testing.T) {
	in := sample()
	in.Extras = []ExtraPayment{{Month: 36, Amount: 10000, Sooner: true}, {Month: 60, Amount: 5000}}
	r := mustCompute(t, in)
	p := r.Plan

	// First extra shortens the loan, payment stays.
	if p.Rows[35].End != 207 || !near(p.Rows[36].Payment, 676.68, 0.01) {
		t.Errorf("after first extra: end %d, payment %.2f", p.Rows[35].End, p.Rows[36].Payment)
	}
	// Second extra lowers the payment, end date stays.
	if p.Months != 207 || p.Rows[60].Payment >= p.Rows[59].Payment {
		t.Errorf("after second extra: %d months, payment %.2f -> %.2f", p.Months, p.Rows[59].Payment, p.Rows[60].Payment)
	}
	if !p.Rows[35].Sooner || p.Rows[59].Sooner {
		t.Error("rows do not record the choice made")
	}
	var paid float64
	for _, row := range p.Rows {
		paid += row.Payment + row.Extra
	}
	if !near(paid, 100000+p.Interest, 0.01) || p.Rows[p.Months-1].Balance != 0 {
		t.Errorf("paid %.2f != principal + interest %.2f", paid, 100000+p.Interest)
	}
	if !(r.ShorterTerm.Interest < p.Interest && p.Interest < r.LowerPayment.Interest) {
		t.Errorf("mixed plan interest %.2f not between all-sooner %.2f and all-lower %.2f",
			p.Interest, r.ShorterTerm.Interest, r.LowerPayment.Interest)
	}

	// All the same choice: the plan equals that strategy.
	in.Extras[0].Sooner = false
	if r := mustCompute(t, in); r.Plan.Interest != r.LowerPayment.Interest {
		t.Error("plan with only 'lower payment' differs from the all-lower strategy")
	}
	in.Extras[0].Sooner, in.Extras[1].Sooner = true, true
	if r := mustCompute(t, in); r.Plan.Interest != r.ShorterTerm.Interest {
		t.Error("plan with only 'finish sooner' differs from the all-sooner strategy")
	}
}

func TestOversizedAndLateExtras(t *testing.T) {
	in := sample()
	in.Extras = []ExtraPayment{{Month: 36, Amount: 500000}, {Month: 100, Amount: 1000}}
	r := mustCompute(t, in)
	if r.LowerPayment.Months != 36 || !near(r.LowerPayment.Extra, 91520.67, 0.01) {
		t.Errorf("payoff: %d months, extra used %.2f", r.LowerPayment.Months, r.LowerPayment.Extra)
	}
	if len(r.Notes) != 2 {
		t.Errorf("want 2 notes, got %v", r.Notes)
	}
}

func TestNoExtrasMeansNoDifference(t *testing.T) {
	in := sample()
	in.Extras = nil
	r := mustCompute(t, in)
	if r.LowerPayment.Interest != r.Base.Interest || r.ShorterTerm.Months != 240 {
		t.Errorf("scenarios differ without extras")
	}
}

func TestComputeRejectsBadInput(t *testing.T) {
	bad := []func(*Input){
		func(i *Input) { i.Principal = 0 },
		func(i *Input) { i.TermMonths = 0 },
		func(i *Input) { i.Rate = -1 },
		func(i *Input) { i.MonthsPaid = 241 },
		func(i *Input) { i.RateChanges[0].Month = 1 },
		func(i *Input) { i.RateChanges = append(i.RateChanges, RateChange{25, 4}) },
		func(i *Input) { i.Extras[0].Month = 0 },
		func(i *Input) { i.Extras[0].Amount = -5 },
	}
	for n, mutate := range bad {
		in := sample()
		mutate(&in)
		if _, err := Compute(in); err == nil {
			t.Errorf("case %d: expected error", n)
		}
	}
}

func TestFormat(t *testing.T) {
	if got := FormatMoney(1234567.891); got != "1,234,567.89" {
		t.Errorf("FormatMoney = %q", got)
	}
	if got := FormatMoney(-950.5); got != "-950.50" {
		t.Errorf("FormatMoney = %q", got)
	}
	if got := FormatDuration(173); got != "14y 5m" {
		t.Errorf("FormatDuration = %q", got)
	}
}
