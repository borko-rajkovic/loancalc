// loancalc is a terminal calculator that shows what an extra payment
// does to a loan: new monthly payment, shorter term and interest saved.
package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"loancalc/internal/ui"
)

func main() {
	// Settings file: the first argument, or the user's config directory.
	path := ui.DefaultPath()
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	if _, err := tea.NewProgram(ui.NewFromFile(path), tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
