# go-parquet-viewer

A Terminal User Interface (TUI) tool for viewing Parquet files, built with Go and Bubble Tea.

## Features

- 📋 **Schema View**: Display column names and types
- 📊 **Data View**: Browse data in a paginated table format
- ⌨️ **Keyboard Navigation**: Intuitive keybindings for easy navigation
- 🎨 **Beautiful TUI**: Clean, modern interface using Bubble Tea

## Installation

### Prerequisites

- Go 1.20 or higher

### Build from source

```bash
# Clone the repository
git clone https://github.com/w0ewh/go-parquet-viewer.git
cd go-parquet-viewer

# Install dependencies
go mod download

# Build the binary
go build -o parquet-viewer ./cmd/parquet-viewer

# (Optional) Install globally
go install ./cmd/parquet-viewer
```

## Usage

```bash
# View a parquet file
parquet-viewer path/to/your/file.parquet
```

### Keyboard Shortcuts

- **↑/↓** or **k/j**: Navigate up/down in the table
- **←/→** or **h/l** or **p/n**: Previous/next page (in data view)
- **Tab**: Toggle between schema view and data view
- **q** or **Ctrl+C**: Quit

## Project Structure

```
go-parquet-viewer/
├── cmd/
│   └── parquet-viewer/
│       └── main.go           # Application entry point
├── internal/
│   ├── reader/
│   │   └── parquet.go        # Parquet file reading logic
│   └── ui/
│       └── model.go          # Bubble Tea UI model and rendering
├── go.mod
└── README.md
```

## Dependencies

- [Bubble Tea](https://github.com/charmbracelet/bubbletea) - TUI framework
- [Bubbles](https://github.com/charmbracelet/bubbles) - TUI components
- [Lip Gloss](https://github.com/charmbracelet/lipgloss) - Style definitions
- [parquet-go](https://github.com/xitongsys/parquet-go) - Parquet file reader

## Development

### Running tests

```bash
go test ./...
```

### Running with go run

```bash
go run ./cmd/parquet-viewer/main.go path/to/file.parquet
```

## Future Enhancements

Potential features to add:

- Column filtering and selection
- Row search and filtering
- Export data to CSV/JSON
- Column sorting
- Better handling of nested/complex types
- Statistics view

## License

MIT License

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.
