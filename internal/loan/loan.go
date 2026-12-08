// Package loan holds the amortisation maths for an annuity loan
// (equal monthly payments) with any number of rate changes and extra payments.
package loan

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// RateChange sets a new yearly rate starting with the given payment number.
type RateChange struct {
	Month int
	Rate  float64 // percent per year
}

// ExtraPayment is a one-time payment made together with the given payment number.
type ExtraPayment struct {
	Month  int
	Amount float64
	Sooner bool // true: keep the payment and finish sooner; false: lower the payment
}

// Input describes the loan.
type Input struct {
	Principal   float64 // amount originally borrowed
	TermMonths  int     // full original term
	Rate        float64 // starting yearly rate, percent
	MonthsPaid  int     // regular payments already made ("today")
	RateChanges []RateChange
	Extras      []ExtraPayment
}

// Mode says what an extra payment changes.
type Mode int

const (
	NoExtras     Mode = iota // ignore extra payments
	LowerPayment             // same end date, smaller monthly payment
	ShorterTerm              // same monthly payment, earlier end date
	AsChosen                 // each extra payment follows its own Sooner choice
)

// Row is one month of the schedule.
type Row struct {
	Rate     float64 // yearly rate used this month
	Payment  float64 // regular payment (interest + principal)
	Interest float64
	Extra    float64 // extra payment made this month
	Balance  float64 // owed after this month
	Sooner   bool    // the extra payment shortened the loan instead of lowering the payment
	End      int     // month in which the loan is due to end, as planned after this month
}

// Scenario is the whole life of the loan under one Mode.
type Scenario struct {
	Start    float64 // amount borrowed
	Rows     []Row
	Months   int     // number of payments until repaid
	Interest float64 // total interest
	Extra    float64 // total extra payments actually used
	Notes    []string
}

// Snapshot is the state of a scenario after a number of payments.
type Snapshot struct {
	Owed         float64
	NextPayment  float64 // 0 when repaid
	InterestPaid float64
	InterestLeft float64
}

// At returns the state after `paid` regular payments.
func (s Scenario) At(paid int) Snapshot {
	snap := Snapshot{Owed: s.Start}
	if paid > len(s.Rows) {
		paid = len(s.Rows)
	}
	for _, r := range s.Rows[:paid] {
		snap.InterestPaid += r.Interest
	}
	if paid > 0 {
		snap.Owed = s.Rows[paid-1].Balance
	}
	if paid < len(s.Rows) {
		snap.NextPayment = s.Rows[paid].Payment
	}
	snap.InterestLeft = s.Interest - snap.InterestPaid
	return snap
}

// PaymentIn returns the regular payment in the given month, false once repaid.
func (s Scenario) PaymentIn(month int) (float64, bool) {
	if month < 1 || month > len(s.Rows) {
		return 0, false
	}
	return s.Rows[month-1].Payment, true
}

// Result is everything the UI shows.
type Result struct {
	Base         Scenario // rate changes only, no extra payments
	Plan         Scenario // extra payments, each with its own choice
	LowerPayment Scenario // extra payments, all lowering the payment
	ShorterTerm  Scenario // extra payments, all shortening the loan

	// Total interest had the starting rate never changed (no extra payments).
	InterestAtStartRate float64
	Notes               []string
}

// Payment returns the fixed monthly payment that repays principal in months.
func Payment(principal, annualPct float64, months int) float64 {
	if months <= 0 || principal <= 0 {
		return 0
	}
	r := annualPct / 1200
	if r == 0 {
		return principal / float64(months)
	}
	return principal * r / (1 - math.Pow(1+r, -float64(months)))
}

// monthsNeeded returns how many payments of `pay` repay the balance.
func monthsNeeded(bal, annualPct, pay float64, limit int) int {
	r := annualPct / 1200
	var n float64
	if r == 0 {
		n = bal / pay
	} else {
		x := 1 - bal*r/pay
		if x <= 0 {
			return limit
		}
		n = -math.Log(x) / math.Log(1+r)
	}
	months := int(math.Ceil(n - 1e-9))
	if months < 1 {
		months = 1
	}
	if months > limit {
		months = limit
	}
	return months
}

func validate(in Input) error {
	switch {
	case in.Principal <= 0:
		return errors.New("Loan amount must be greater than zero.")
	case in.TermMonths <= 0:
		return errors.New("Loan term must be at least 1 month.")
	case in.TermMonths > 1200:
		return errors.New("Loan term cannot be longer than 1200 months.")
	case in.Rate < 0 || in.Rate > 100:
		return errors.New("Starting rate must be between 0 and 100%.")
	case in.MonthsPaid < 0 || in.MonthsPaid > in.TermMonths:
		return fmt.Errorf("Payments made so far must be between 0 and %d.", in.TermMonths)
	}
	seen := map[int]bool{}
	for i, rc := range in.RateChanges {
		switch {
		case rc.Month < 2 || rc.Month > in.TermMonths:
			return fmt.Errorf("Rate change %d: month must be between 2 and %d. (Month 1 uses the starting rate.)", i+1, in.TermMonths)
		case rc.Rate < 0 || rc.Rate > 100:
			return fmt.Errorf("Rate change %d: rate must be between 0 and 100%%.", i+1)
		case seen[rc.Month]:
			return fmt.Errorf("Rate change %d: there is already a rate change in month %d.", i+1, rc.Month)
		}
		seen[rc.Month] = true
	}
	for i, e := range in.Extras {
		switch {
		case e.Month < 1 || e.Month > in.TermMonths:
			return fmt.Errorf("Extra payment %d: month must be between 1 and %d.", i+1, in.TermMonths)
		case e.Amount < 0:
			return fmt.Errorf("Extra payment %d: amount cannot be negative.", i+1)
		}
	}
	return nil
}

// simulate runs the loan month by month from the first payment.
func simulate(in Input, mode Mode) Scenario {
	rates := map[int]float64{}
	for _, rc := range in.RateChanges {
		rates[rc.Month] = rc.Rate
	}
	extras := map[int]float64{}
	sooner := map[int]bool{} // per month: finish sooner instead of lowering the payment
	if mode != NoExtras {
		for _, e := range in.Extras {
			extras[e.Month] += e.Amount
			sooner[e.Month] = mode == ShorterTerm || (mode == AsChosen && e.Sooner)
		}
	}

	s := Scenario{Start: in.Principal}
	bal, rate, end := in.Principal, in.Rate, in.TermMonths
	pay := Payment(bal, rate, end)
	reduced := map[int]float64{}

	for m := 1; m <= end && bal > 0; m++ {
		if r, ok := rates[m]; ok && r != rate {
			rate = r
			pay = Payment(bal, rate, end-m+1)
		}
		interest := bal * rate / 1200
		principal := math.Min(pay-interest, bal)
		if m == end {
			principal = bal
		}
		bal -= principal
		if bal < 0.005 {
			bal = 0
		}
		row := Row{Rate: rate, Payment: interest + principal, Interest: interest}

		if x := extras[m]; x > 0 && bal > 0 {
			if x > bal {
				x = bal
				reduced[m] = x
			}
			bal -= x
			if bal < 0.005 {
				bal = 0
			}
			row.Extra, row.Sooner = x, sooner[m]
			if bal > 0 {
				if sooner[m] {
					end = m + monthsNeeded(bal, rate, pay, end-m)
				} else {
					pay = Payment(bal, rate, end-m)
				}
			}
		}

		row.Balance, row.End = bal, end
		s.Rows = append(s.Rows, row)
		s.Interest += interest
		s.Extra += row.Extra
	}
	s.Months = len(s.Rows)

	months := make([]int, 0, len(extras))
	for m := range extras {
		months = append(months, m)
	}
	sort.Ints(months)
	for _, m := range months {
		switch {
		case extras[m] <= 0:
		case m > s.Months || s.Rows[m-1].Extra == 0:
			s.Notes = append(s.Notes, fmt.Sprintf("Extra payment in month %d is not needed - the loan is already repaid by then.", m))
		case reduced[m] > 0:
			s.Notes = append(s.Notes, fmt.Sprintf("Extra payment in month %d is more than what is owed - only %s is used.", m, FormatMoney(reduced[m])))
		}
	}
	return s
}

// Compute runs the loan with and without the extra payments.
func Compute(in Input) (*Result, error) {
	if err := validate(in); err != nil {
		return nil, err
	}
	res := &Result{
		Base:         simulate(in, NoExtras),
		Plan:         simulate(in, AsChosen),
		LowerPayment: simulate(in, LowerPayment),
		ShorterTerm:  simulate(in, ShorterTerm),
	}
	res.InterestAtStartRate = Payment(in.Principal, in.Rate, in.TermMonths)*float64(in.TermMonths) - in.Principal
	res.Notes = res.Plan.Notes
	return res, nil
}
