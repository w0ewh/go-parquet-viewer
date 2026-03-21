package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/w0ewh/go-parquet-viewer/internal/reader"
)

const (
	pageSize        = 20 // Number of rows per page
	defaultColWidth = 15 // Default column width
)

type viewMode int

const (
	schemaView viewMode = iota
	dataView
	columnSelectView
)

type inputMode int

const (
	inputNone inputMode = iota
	inputSearch
	inputFilter
)

// columnFilter represents a column-specific filter
type columnFilter struct {
	Column string
	Value  string
}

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
	colWidth      int

	// Search and filter state
	allRows      []map[string]string
	filteredRows []map[string]string
	searchInput  textinput.Model
	filterInput  textinput.Model
	searchQuery  string
	filters      []columnFilter
	inputMode    inputMode

	// Horizontal column scrolling
	colOffset int

	// Expanded view state
	expanded bool

	// Column selection
	selectedCols    map[string]bool
	colSelectCursor int
}

// keyMap defines keyboard shortcuts
type keyMap struct {
	Up             key.Binding
	Down           key.Binding
	NextPage       key.Binding
	PrevPage       key.Binding
	ColRight       key.Binding
	ColLeft        key.Binding
	Toggle         key.Binding
	Search         key.Binding
	Filter         key.Binding
	TruncateToggle key.Binding
	ClearQuery     key.Binding
	ColSelect      key.Binding
	Quit           key.Binding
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
	ColRight: key.NewBinding(
		key.WithKeys("]"),
		key.WithHelp("]", "scroll cols right"),
	),
	ColLeft: key.NewBinding(
		key.WithKeys("["),
		key.WithHelp("[", "scroll cols left"),
	),
	Toggle: key.NewBinding(
		key.WithKeys("tab"),
		key.WithHelp("tab", "toggle schema/data"),
	),
	Search: key.NewBinding(
		key.WithKeys("/"),
		key.WithHelp("/", "search"),
	),
	Filter: key.NewBinding(
		key.WithKeys("f"),
		key.WithHelp("f", "filter"),
	),
	TruncateToggle: key.NewBinding(
		key.WithKeys("t"),
		key.WithHelp("t", "toggle truncate"),
	),
	ClearQuery: key.NewBinding(
		key.WithKeys("c"),
		key.WithHelp("c", "clear filters"),
	),
	ColSelect: key.NewBinding(
		key.WithKeys("C"),
		key.WithHelp("C", "select columns"),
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

	// Load all rows into memory for searching and filtering
	allRows, err := pr.ReadAllRows()
	if err != nil {
		pr.Close()
		return nil, err
	}

	totalPages := int(pr.NumRows) / pageSize
	if int(pr.NumRows)%pageSize != 0 {
		totalPages++
	}
	if totalPages == 0 {
		totalPages = 1
	}

	// Initialize search input
	searchInput := textinput.New()
	searchInput.Placeholder = "Search all columns..."
	searchInput.CharLimit = 100
	searchInput.Width = 50

	// Initialize filter input
	filterInput := textinput.New()
	filterInput.Placeholder = "column:value"
	filterInput.CharLimit = 100
	filterInput.Width = 50

	// Initialize column selection — all selected by default
	selectedCols := make(map[string]bool, len(pr.Schema))
	for _, f := range pr.Schema {
		selectedCols[f.InName] = true
	}

	m := &Model{
		parquetReader:   pr,
		currentPage:     0,
		totalPages:      totalPages,
		mode:            columnSelectView,
		ready:           true,
		filePath:        filePath,
		allRows:         allRows,
		filteredRows:    allRows,
		searchInput:     searchInput,
		filterInput:     filterInput,
		searchQuery:     "",
		filters:         []columnFilter{},
		inputMode:       inputNone,
		colWidth:        defaultColWidth,
		selectedCols:    selectedCols,
		colSelectCursor: 0,
	}

	return m, nil
}

// Init initializes the model
func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Close() {
	if m.parquetReader != nil {
		m.parquetReader.Close()
	}

}

// Update handles messages
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.updateTableSize(msg.Width, msg.Height)
		if m.mode != columnSelectView {
			m.updateTable()
		}
		return m, nil

	case tea.KeyMsg:
		// Column selection mode has its own handler
		if m.mode == columnSelectView {
			return m.updateColumnSelect(msg)
		}

		// Handle input mode (search/filter)
		if m.inputMode != inputNone {
			switch msg.String() {
			case "enter":
				// Apply the input
				switch m.inputMode {
				case inputSearch:
					m.searchQuery = m.searchInput.Value()
					m.searchInput.SetValue("")
				case inputFilter:
					if filter, ok := parseColumnFilter(m.filterInput.Value()); ok {
						m.filters = append(m.filters, filter)
					}
					m.filterInput.SetValue("")
				}
				m.inputMode = inputNone
				m.applyFilters()
				m.updateTable()
				return m, nil

			case "esc":
				// Cancel input
				m.inputMode = inputNone
				m.searchInput.SetValue("")
				m.filterInput.SetValue("")
				return m, nil

			default:
				// Forward to the active text input
				var cmd tea.Cmd
				switch m.inputMode {
				case inputSearch:
					m.searchInput, cmd = m.searchInput.Update(msg)
				case inputFilter:
					m.filterInput, cmd = m.filterInput.Update(msg)
				}
				return m, cmd
			}
		}

		// Normal mode key handling
		switch {
		case key.Matches(msg, keys.Quit):
			m.Close()
			return m, tea.Quit

		case key.Matches(msg, keys.Search):
			if m.mode == dataView {
				m.inputMode = inputSearch
				m.searchInput.Focus()
				return m, textinput.Blink
			}
			return m, nil

		case key.Matches(msg, keys.Filter):
			if m.mode == dataView {
				m.inputMode = inputFilter
				m.filterInput.Focus()
				return m, textinput.Blink
			}
			return m, nil

		case key.Matches(msg, keys.ClearQuery):
			if m.searchQuery != "" || len(m.filters) > 0 {
				m.searchQuery = ""
				m.filters = []columnFilter{}
				m.applyFilters()
				m.updateTable()
			}
			return m, nil

		case key.Matches(msg, keys.ColRight):
			if m.mode == dataView {
				maxOffset := max(0, len(m.selectedSchema())-1)
				if m.colOffset < maxOffset {
					m.colOffset++
					m.updateTable()
				}
			}
			return m, nil

		case key.Matches(msg, keys.ColLeft):
			if m.mode == dataView && m.colOffset > 0 {
				m.colOffset--
				m.updateTable()
			}
			return m, nil

		case key.Matches(msg, keys.ColSelect):
			m.mode = columnSelectView
			return m, nil

		case key.Matches(msg, keys.Toggle):
			if m.mode == schemaView {
				m.mode = dataView
			} else {
				m.mode = schemaView
				m.colOffset = 0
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

		case key.Matches(msg, keys.TruncateToggle):
			if m.mode == dataView {
				m.expanded = !m.expanded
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

// selectedSchema returns schema fields filtered to only those the user has selected.
func (m *Model) selectedSchema() []reader.SchemaField {
	var fields []reader.SchemaField
	for _, f := range m.parquetReader.Schema {
		if m.selectedCols[f.InName] {
			fields = append(fields, f)
		}
	}
	return fields
}

// buildSchemaTable builds the schema view table
func (m *Model) buildSchemaTable() {
	columns := []table.Column{
		{Title: "#", Width: 5},
		{Title: "Column Name", Width: 30},
		{Title: "Physical Type", Width: 15},
		{Title: "Logical Type", Width: 20},
	}

	rows := []table.Row{}
	rowNum := 1
	for _, field := range m.selectedSchema() {
		rows = append(rows, table.Row{
			fmt.Sprintf("%d", rowNum),
			field.Name,
			field.Type.String(),
			string(field.ConvertedType),
		})
		rowNum++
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
	visibleFields, _, _ := m.visibleSchemaFields()

	// Build columns from visible schema fields
	columns := []table.Column{}
	columns = append(columns, table.Column{Title: "#", Width: 6})

	for _, field := range visibleFields {
		columns = append(columns, table.Column{
			Title: field.Name,
			Width: m.colWidth,
		})
	}

	// When expanded, size each column to its actual content
	if m.expanded {
		for i, field := range visibleFields {
			maxLen := len(field.Name)
			for _, row := range m.filteredRows {
				val := reader.FormatValue(field, row[field.InName])
				if len(val) > maxLen {
					maxLen = len(val)
				}
			}
			if maxLen < 100 {
				// Expand horizontally to fit full content
				columns[i+1].Width = maxLen + 2
			}
			// >= 100 chars: keep default width; full content shown in detail panel
		}
	}

	// Get current page of filtered data
	offset := m.currentPage * pageSize
	endIdx := min(offset+pageSize, len(m.filteredRows))

	var data []map[string]string
	if offset < len(m.filteredRows) {
		data = m.filteredRows[offset:endIdx]
	}

	// Build rows
	rows := []table.Row{}
	for i, rowData := range data {
		row := table.Row{fmt.Sprintf("%d", offset+i+1)}

		for _, field := range visibleFields {
			value := rowData[field.InName]
			// Use FormatValue to handle date/time formatting
			row = append(row, reader.FormatValue(field, value))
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

// visibleSchemaFields returns the subset of schema fields visible given colOffset and terminal width.
func (m *Model) visibleSchemaFields() ([]reader.SchemaField, int, int) {
	schema := m.selectedSchema()
	total := len(schema)
	if total == 0 {
		return nil, 0, 0
	}

	// Clamp colOffset
	if m.colOffset >= total {
		m.colOffset = total - 1
	}

	// Determine how many columns fit: available width minus # col (6) minus borders
	colWidth := m.colWidth
	availWidth := m.termWidth - 6 - 4 // 4 for outer borders/padding
	if availWidth <= 0 {
		availWidth = colWidth * 3 // fallback when size not yet known
	}
	maxVisible := max(1, availWidth/(colWidth+1))

	end := min(m.colOffset+maxVisible, total)

	return schema[m.colOffset:end], m.colOffset + 1, end
}

// tableHeight returns the appropriate table height based on terminal size
func (m *Model) tableHeight() int {
	if m.termHeight > 0 {
		return max(m.termHeight-10, 5)
	}
	return pageSize
}

// applyFilters applies search and column filters to the data
func (m *Model) applyFilters() {
	m.filteredRows = m.allRows

	// Apply column filters
	for _, filter := range m.filters {
		filtered := make([]map[string]string, 0)
		filterValueLower := strings.ToLower(filter.Value)

		// Resolve the InName for the column the user typed (display name)
		var matchField *reader.SchemaField
		for i := range m.parquetReader.Schema {
			if m.parquetReader.Schema[i].Name == filter.Column {
				f := m.parquetReader.Schema[i]
				matchField = &f
				break
			}
		}
		if matchField == nil {
			continue // unknown column, skip
		}

		for _, row := range m.filteredRows {
			if val, ok := row[matchField.InName]; ok {
				if strings.Contains(strings.ToLower(val), filterValueLower) {
					filtered = append(filtered, row)
				}
			}
		}
		m.filteredRows = filtered
	}

	// Apply search query (searches all columns)
	if m.searchQuery != "" {
		searchLower := strings.ToLower(m.searchQuery)
		filtered := make([]map[string]string, 0)

		for _, row := range m.filteredRows {
			match := false
			for _, field := range m.parquetReader.Schema {
				val := row[field.InName]
				if strings.Contains(strings.ToLower(val), searchLower) {
					match = true
					break
				}
			}
			if match {
				filtered = append(filtered, row)
			}
		}
		m.filteredRows = filtered
	}

	// Recalculate pagination
	numRows := len(m.filteredRows)
	m.totalPages = numRows / pageSize
	if numRows%pageSize != 0 {
		m.totalPages++
	}
	if m.totalPages == 0 {
		m.totalPages = 1
	}

	// Reset to first page
	m.currentPage = 0
}

// parseColumnFilter parses a "column:value" filter string
func parseColumnFilter(input string) (columnFilter, bool) {
	parts := strings.SplitN(input, ":", 2)
	if len(parts) != 2 {
		return columnFilter{}, false
	}
	return columnFilter{
		Column: strings.TrimSpace(parts[0]),
		Value:  strings.TrimSpace(parts[1]),
	}, true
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

// renderDetailPanel renders full content for columns whose values are >= 100 chars
func (m *Model) renderDetailPanel(b *strings.Builder) {
	cursor := m.table.Cursor()
	offset := m.currentPage * pageSize
	rowIdx := offset + cursor
	if rowIdx >= len(m.filteredRows) {
		return
	}
	rowData := m.filteredRows[rowIdx]
	visibleFields, _, _ := m.visibleSchemaFields()

	type longEntry struct {
		name string
		val  string
	}
	var entries []longEntry
	for _, field := range visibleFields {
		val := reader.FormatValue(field, rowData[field.InName])
		if len(val) >= 100 {
			entries = append(entries, longEntry{field.Name, val})
		}
	}
	if len(entries) == 0 {
		return
	}

	wrapWidth := max(min(m.termWidth-6, 120), 20)
	labelStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86"))
	panelStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("63")).
		Padding(0, 1).
		Width(wrapWidth + 2)

	var parts []string
	for _, e := range entries {
		wrapped := wordWrap(e.val, wrapWidth)
		parts = append(parts, labelStyle.Render(e.name+":")+"\n"+wrapped)
	}
	b.WriteString(panelStyle.Render(strings.Join(parts, "\n\n")))
	b.WriteString("\n\n")
}

// updateColumnSelect handles key events in column selection mode.
func (m *Model) updateColumnSelect(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	schema := m.parquetReader.Schema
	switch msg.String() {
	case "up", "k":
		if m.colSelectCursor > 0 {
			m.colSelectCursor--
		}
	case "down", "j":
		if m.colSelectCursor < len(schema)-1 {
			m.colSelectCursor++
		}
	case " ":
		field := schema[m.colSelectCursor]
		m.selectedCols[field.InName] = !m.selectedCols[field.InName]
	case "a":
		allSelected := true
		for _, f := range schema {
			if !m.selectedCols[f.InName] {
				allSelected = false
				break
			}
		}
		for _, f := range schema {
			m.selectedCols[f.InName] = !allSelected
		}
	case "enter":
		if m.countSelected() > 0 {
			m.colOffset = 0
			m.mode = dataView
			m.updateTable()
		}
	case "esc":
		if m.countSelected() > 0 {
			m.mode = dataView
		}
	case "q", "ctrl+c":
		m.Close()
		return m, tea.Quit
	}
	return m, nil
}

// countSelected returns the number of currently selected columns.
func (m *Model) countSelected() int {
	n := 0
	for _, v := range m.selectedCols {
		if v {
			n++
		}
	}
	return n
}

// viewColumnSelect renders the column selection screen.
func (m *Model) viewColumnSelect() string {
	var b strings.Builder

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("205")).
		Padding(0, 1)

	fileInfo, _ := m.parquetReader.GetFileInfo()
	b.WriteString(titleStyle.Render("Parquet Viewer — Select Columns"))
	b.WriteString("\n")
	b.WriteString(fileInfo)
	b.WriteString("\n\n")

	schema := m.parquetReader.Schema

	// Determine visible window so list doesn't overflow the terminal
	viewHeight := m.termHeight - 10
	if viewHeight < 5 {
		viewHeight = 5
	}
	if viewHeight > len(schema) {
		viewHeight = len(schema)
	}
	start := m.colSelectCursor - viewHeight/2
	if start < 0 {
		start = 0
	}
	end := start + viewHeight
	if end > len(schema) {
		end = len(schema)
		start = max(0, end-viewHeight)
	}

	cursorStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("229")).Background(lipgloss.Color("57"))
	normalStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	checkedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("82"))
	uncheckedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	typeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

	if start > 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render(fmt.Sprintf("  ▲ %d more above", start)))
		b.WriteString("\n")
	}

	for i := start; i < end; i++ {
		field := schema[i]
		var check string
		if m.selectedCols[field.InName] {
			check = checkedStyle.Render("[✓]")
		} else {
			check = uncheckedStyle.Render("[ ]")
		}
		typeInfo := typeStyle.Render(field.Type.String())
		if field.ConvertedType != "" {
			typeInfo = typeStyle.Render(field.Type.String() + " / " + string(field.ConvertedType))
		}
		var line string
		if i == m.colSelectCursor {
			checkStr := "[ ]"
			if m.selectedCols[field.InName] {
				checkStr = "[✓]"
			}
			line = cursorStyle.Render(fmt.Sprintf(" %s %-30s  %s", checkStr, field.Name, field.Type.String()))
		} else {
			if m.selectedCols[field.InName] {
				line = normalStyle.Render(" ") + check + normalStyle.Render(fmt.Sprintf(" %-30s  ", field.Name)) + typeInfo
			} else {
				line = normalStyle.Render(" ") + check + uncheckedStyle.Render(fmt.Sprintf(" %-30s  ", field.Name)) + typeInfo
			}
		}
		b.WriteString(line)
		b.WriteString("\n")
	}

	if end < len(schema) {
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render(fmt.Sprintf("  ▼ %d more below", len(schema)-end)))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	selected := m.countSelected()
	countStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86"))
	b.WriteString(countStyle.Render(fmt.Sprintf("%d of %d columns selected", selected, len(schema))))
	b.WriteString("\n\n")

	helpStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	enterHint := "enter: open"
	if selected == 0 {
		enterHint = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Render("select at least 1 column")
	}
	b.WriteString(helpStyle.Render("↑/↓: navigate • space: toggle • a: all/none • ") + enterHint + helpStyle.Render(" • q: quit"))

	return b.String()
}

// View renders the UI
func (m *Model) View() string {
	if !m.ready {
		return "Loading..."
	}

	if m.mode == columnSelectView {
		return m.viewColumnSelect()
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
		pageInfo := fmt.Sprintf("📊 Data View - Page %d/%d", m.currentPage+1, m.totalPages)
		if len(m.filteredRows) < len(m.allRows) {
			pageInfo += fmt.Sprintf(" (%d of %d rows)", len(m.filteredRows), len(m.allRows))
		}
		_, colStart, colEnd := m.visibleSchemaFields()
		totalCols := len(m.selectedSchema())
		if totalCols > 0 && colEnd < totalCols {
			pageInfo += fmt.Sprintf(" | cols %d-%d of %d", colStart, colEnd, totalCols)
		} else if totalCols > 0 && colStart > 1 {
			pageInfo += fmt.Sprintf(" | cols %d-%d of %d", colStart, colEnd, totalCols)
		}
		b.WriteString(modeStyle.Render(pageInfo))
	}
	b.WriteString("\n")

	// Active filters/search status
	if m.searchQuery != "" || len(m.filters) > 0 {
		filterStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("214")).
			Italic(true)

		var status []string
		if m.searchQuery != "" {
			status = append(status, fmt.Sprintf("Search: '%s'", m.searchQuery))
		}
		for _, f := range m.filters {
			status = append(status, fmt.Sprintf("Filter: %s=%s", f.Column, f.Value))
		}

		b.WriteString(filterStyle.Render(strings.Join(status, " | ")))
		b.WriteString("\n")
	}
	b.WriteString("\n")

	// Table
	tv := m.table.View()
	b.WriteString(tv)
	b.WriteString("\n\n")

	// Detail panel: vertically show long-content columns for the selected row
	if m.expanded && m.mode == dataView {
		m.renderDetailPanel(&b)
	}

	// Input fields (when in input mode)
	switch m.inputMode {
	case inputSearch:
		inputStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("205"))
		b.WriteString(inputStyle.Render("Search: "))
		b.WriteString(m.searchInput.View())
		b.WriteString("\n")
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render("Press Enter to search, Esc to cancel"))
		b.WriteString("\n")
	case inputFilter:
		inputStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("205"))
		b.WriteString(inputStyle.Render("Filter (column:value): "))
		b.WriteString(m.filterInput.View())
		b.WriteString("\n")
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render("Press Enter to apply, Esc to cancel"))
		b.WriteString("\n")
	}

	// Help
	helpStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("241"))

	help := []string{
		"↑/↓: navigate",
	}

	if m.mode == dataView {
		help = append(help, "←/→: page")
		if len(m.selectedSchema()) > 1 {
			_, colStart, colEnd := m.visibleSchemaFields()
			if colEnd-colStart+1 < len(m.selectedSchema()) {
				help = append(help, "[/]: scroll cols")
			}
		}
		help = append(help, "/: search", "f: filter")
		if m.searchQuery != "" || len(m.filters) > 0 {
			help = append(help, "c: clear")
		}
		if m.expanded {
			help = append(help, "t: collapse")
		} else {
			help = append(help, "t: expand")
		}
		help = append(help, "C: select cols")
	}

	help = append(help, "tab: toggle view", "q: quit")

	b.WriteString(helpStyle.Render(strings.Join(help, " • ")))

	return b.String()
}

// wordWrap wraps text at word boundaries to fit within the given width
func wordWrap(text string, width int) string {
	if width <= 0 || len(text) <= width {
		return text
	}
	var lines []string
	for len(text) > width {
		pos := strings.LastIndex(text[:width], " ")
		if pos <= 0 {
			pos = width
		}
		lines = append(lines, text[:pos])
		text = strings.TrimLeft(text[pos:], " ")
	}
	if len(text) > 0 {
		lines = append(lines, text)
	}
	return strings.Join(lines, "\n")
}
