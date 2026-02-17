package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/w0ewh/go-parquet-viewer/internal/reader"
)

const (
	pageSize = 20 // Number of rows per page
)

type viewMode int

const (
	schemaView viewMode = iota
	dataView
)

// Model represents the application state
type Model struct {
	parquetReader *reader.ParquetReader
	table         table.Model
	currentPage   int
	totalPages    int
	mode          viewMode
	err           error
	ready         bool
	filePath      string
	termWidth     int
	termHeight    int
}

// keyMap defines keyboard shortcuts
type keyMap struct {
	Up       key.Binding
	Down     key.Binding
	NextPage key.Binding
	PrevPage key.Binding
	Toggle   key.Binding
	Quit     key.Binding
}

var keys = keyMap{
	Up: key.NewBinding(
		key.WithKeys("up", "k"),
		key.WithHelp("↑/k", "move up"),
	),
	Down: key.NewBinding(
		key.WithKeys("down", "j"),
		key.WithHelp("↓/j", "move down"),
	),
	NextPage: key.NewBinding(
		key.WithKeys("right", "l", "n", "pgdown"),
		key.WithHelp("→/l/n", "next page"),
	),
	PrevPage: key.NewBinding(
		key.WithKeys("left", "h", "p", "pgup"),
		key.WithHelp("←/h/p", "prev page"),
	),
	Toggle: key.NewBinding(
		key.WithKeys("tab"),
		key.WithHelp("tab", "toggle schema/data"),
	),
	Quit: key.NewBinding(
		key.WithKeys("q", "ctrl+c"),
		key.WithHelp("q", "quit"),
	),
}

// NewModel creates a new model
func NewModel(filePath string) (*Model, error) {
	pr, err := reader.NewParquetReader(filePath)
	if err != nil {
		return nil, err
	}

	totalPages := int(pr.NumRows) / pageSize
	if int(pr.NumRows)%pageSize != 0 {
		totalPages++
	}
	if totalPages == 0 {
		totalPages = 1
	}

	m := &Model{
		parquetReader: pr,
		currentPage:   0,
		totalPages:    totalPages,
		mode:          dataView,
		ready:         true,
		filePath:      filePath,
	}

	// Initialize table
	m.updateTable()

	return m, nil
}

// Init initializes the model
func (m *Model) Init() tea.Cmd {
	return nil
}

// Update handles messages
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.updateTableSize(msg.Width, msg.Height)
		m.updateTable()
		return m, nil

	case tea.KeyMsg:
		switch {
		case key.Matches(msg, keys.Quit):
			m.parquetReader.Close()
			return m, tea.Quit

		case key.Matches(msg, keys.Toggle):
			if m.mode == schemaView {
				m.mode = dataView
			} else {
				m.mode = schemaView
			}
			m.updateTable()
			return m, nil

		case key.Matches(msg, keys.NextPage):
			if m.mode == dataView && m.currentPage < m.totalPages-1 {
				m.currentPage++
				m.updateTable()
			}
			return m, nil

		case key.Matches(msg, keys.PrevPage):
			if m.mode == dataView && m.currentPage > 0 {
				m.currentPage--
				m.updateTable()
			}
			return m, nil
		}
	}

	// Update table with any key events
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

// updateTable refreshes the table content based on current mode and page
func (m *Model) updateTable() {
	if m.mode == schemaView {
		m.buildSchemaTable()
	} else {
		m.buildDataTable()
	}
}

// buildSchemaTable builds the schema view table
func (m *Model) buildSchemaTable() {
	columns := []table.Column{
		{Title: "#", Width: 5},
		{Title: "Column Name", Width: 40},
		{Title: "Type", Width: 20},
	}

	rows := []table.Row{}
	for i, field := range m.parquetReader.Schema {
		rows = append(rows, table.Row{
			fmt.Sprintf("%d", i+1),
			field.Name,
			field.Type,
		})
	}

	m.table = table.New(
		table.WithColumns(columns),
		table.WithRows(rows),
		table.WithFocused(true),
		table.WithHeight(m.tableHeight()),
	)

	// Reset cursor to the top
	m.table.SetCursor(0)

	m.applyTableStyles()
}

// buildDataTable builds the data view table
func (m *Model) buildDataTable() {
	// Build columns from schema
	columns := []table.Column{}
	columns = append(columns, table.Column{Title: "#", Width: 6})

	for _, field := range m.parquetReader.Schema {
		columns = append(columns, table.Column{
			Title: field.Name,
			Width: 15,
		})
	}

	// Read current page of data
	offset := int64(m.currentPage * pageSize)
	data, err := m.parquetReader.ReadRows(offset, pageSize)
	if err != nil {
		m.err = err
		return
	}

	// Build rows
	rows := []table.Row{}
	for i, rowData := range data {
		row := table.Row{fmt.Sprintf("%d", offset+int64(i)+1)}

		for _, field := range m.parquetReader.Schema {
			value := rowData[field.Name]
			row = append(row, fmt.Sprintf("%v", value))
		}

		rows = append(rows, row)
	}

	m.table = table.New(
		table.WithColumns(columns),
		table.WithRows(rows),
		table.WithFocused(true),
		table.WithHeight(m.tableHeight()),
	)

	// Reset cursor to the top
	m.table.SetCursor(0)

	m.applyTableStyles()
}

// tableHeight returns the appropriate table height based on terminal size
func (m *Model) tableHeight() int {
	if m.termHeight > 0 {
		return max(m.termHeight-10, 5)
	}
	return pageSize
}

// applyTableStyles applies consistent styling to the table
func (m *Model) applyTableStyles() {
	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240")).
		BorderBottom(true).
		Bold(true)
	s.Selected = s.Selected.
		Foreground(lipgloss.Color("229")).
		Background(lipgloss.Color("57")).
		Bold(false)
	m.table.SetStyles(s)
}

// updateTableSize adjusts the table size based on terminal dimensions
func (m *Model) updateTableSize(width, height int) {
	m.termWidth = width
	m.termHeight = height
}

// View renders the UI
func (m *Model) View() string {
	if !m.ready {
		return "Loading..."
	}

	if m.err != nil {
		return fmt.Sprintf("Error: %v\n\nPress q to quit.", m.err)
	}

	var b strings.Builder

	// Title
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("205")).
		Padding(0, 1)

	fileInfo, _ := m.parquetReader.GetFileInfo()
	b.WriteString(titleStyle.Render("Parquet Viewer"))
	b.WriteString("\n")
	b.WriteString(fileInfo)
	b.WriteString("\n\n")

	// Mode indicator
	modeStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("86"))

	if m.mode == schemaView {
		b.WriteString(modeStyle.Render("📋 Schema View"))
	} else {
		b.WriteString(modeStyle.Render(fmt.Sprintf("📊 Data View - Page %d/%d", m.currentPage+1, m.totalPages)))
	}
	b.WriteString("\n\n")

	// Table
	tv := m.table.View()
	b.WriteString(tv)
	b.WriteString("\n\n")

	// Help
	helpStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("241"))

	help := []string{
		"↑/↓: navigate",
	}

	if m.mode == dataView {
		help = append(help, "←/→: prev/next page")
	}

	help = append(help, "tab: toggle view", "q: quit")

	b.WriteString(helpStyle.Render(strings.Join(help, " • ")))

	return b.String()
}
