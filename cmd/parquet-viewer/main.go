package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/w0ewh/go-parquet-viewer/internal/ui"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: parquet-viewer <parquet-file>")
		os.Exit(1)
	}

	filePath := os.Args[1]

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		fmt.Printf("Error: file '%s' does not exist\n", filePath)
		os.Exit(1)
	}

	// Initialize the UI
	model, err := ui.NewModel(filePath)
	if err != nil {
		fmt.Printf("Error loading parquet file: %v\n", err)
		model.Close()
		os.Exit(1)
	}

	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error running program: %v\n", err)
		model.Close()
		os.Exit(1)
	}
}
