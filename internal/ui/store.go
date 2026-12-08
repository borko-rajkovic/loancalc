package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// fileRow is one rate change or extra payment in the settings file.
type fileRow struct {
	Month  string `json:"month"`
	Value  string `json:"value"`
	Sooner bool   `json:"finish_sooner,omitempty"` // extra payments only
}

// fileData is the settings file: the form exactly as typed.
type fileData struct {
	Amount        string    `json:"loan_amount"`
	Term          string    `json:"term_months"`
	Rate          string    `json:"starting_rate"`
	Paid          string    `json:"payments_made"`
	RateChanges   []fileRow `json:"rate_changes"`
	ExtraPayments []fileRow `json:"extra_payments"`
}

// DefaultPath is where settings live when no file is named: loancalc.json next to
// the program if that file exists, otherwise the user's config directory.
func DefaultPath() string {
	if exe, err := os.Executable(); err == nil {
		local := filepath.Join(filepath.Dir(exe), "loancalc.json")
		if _, err := os.Stat(local); err == nil {
			return local
		}
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "loancalc.json"
	}
	return filepath.Join(dir, "loancalc", "settings.json")
}

// NewFromFile builds the model from a settings file. A missing file gives the example values.
func NewFromFile(path string) Model {
	m := New()
	m.path = path
	if err := m.load(); err != nil && !os.IsNotExist(err) {
		m.status = "Could not read " + path + ": " + err.Error()
	}
	return m
}

func rowsOf(pairs []pair) []fileRow {
	rows := []fileRow{}
	for _, p := range pairs {
		rows = append(rows, fileRow{p.month.Value(), p.value.Value(), p.sooner})
	}
	return rows
}

func pairsOf(rows []fileRow) []pair {
	var pairs []pair
	for _, r := range rows {
		p := newPair(r.Month, r.Value)
		p.sooner = r.Sooner
		pairs = append(pairs, p)
	}
	return pairs
}

// save writes the form to the settings file.
func (m *Model) save() {
	d := fileData{
		Amount: m.base[0].Value(), Term: m.base[1].Value(), Rate: m.base[2].Value(), Paid: m.base[3].Value(),
		RateChanges: rowsOf(m.rates), ExtraPayments: rowsOf(m.extras),
	}
	data, err := json.MarshalIndent(d, "", "  ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(m.path), 0o755)
	}
	if err == nil {
		err = os.WriteFile(m.path, append(data, '\n'), 0o644)
	}
	if err != nil {
		m.status = "Could not save: " + err.Error()
		return
	}
	m.status = "Saved to " + m.path
}

// load replaces the form with the settings file. On error the form is unchanged.
func (m *Model) load() error {
	data, err := os.ReadFile(m.path)
	if err != nil {
		return err
	}
	var d fileData
	if err := json.Unmarshal(data, &d); err != nil {
		return err
	}
	for i, v := range []string{d.Amount, d.Term, d.Rate, d.Paid} {
		m.base[i].SetValue(v)
	}
	m.rates, m.extras = pairsOf(d.RateChanges), pairsOf(d.ExtraPayments)
	m.setFocus(0)
	m.refresh()
	return nil
}
