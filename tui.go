package main

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/table"
)

type model struct {
	files        []FileRecord
	providers    []string // lista dei provider_code disponibili
	activeTab    int      // indice del provider selezionato
	loading      bool
	err          error
	queryDur     time.Duration
	table        table.Model
}

// messaggio per dati caricati
type filesMsg struct {
	files    []FileRecord
	duration time.Duration
	err      error
}

// inizializza model
func initialModel() model {
	return model{
		files:    []FileRecord{},
		providers: []string{},
		activeTab: 0,
		loading:  true,
	}
}

func (m model) Init() tea.Cmd {
	return loadFilesCmd
}

// comando per caricare files
func loadFilesCmd() tea.Msg {
	start := time.Now()

	conn, err := connectDB()
	if err != nil {
		return filesMsg{err: err}
	}
	defer conn.Close(context.Background())

	files, err := fetchFiles(conn)
	duration := time.Since(start)

	return filesMsg{
		files:    files,
		duration: duration,
		err:      err,
	}
}

// helper
func formatTimePtr(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.Format("15:04:05")
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

// Update
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case filesMsg:
		m.loading = false
		m.err = msg.err
		m.files = msg.files
		m.queryDur = msg.duration

		// costruire lista provider unica
		providerMap := map[string]struct{}{}
		for _, f := range m.files {
			providerMap[f.ProviderCode] = struct{}{}
		}
		m.providers = []string{}
		for p := range providerMap {
			m.providers = append(m.providers, p)
		}

		// inizializzare tabella
		m.updateTable()
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {

		case "q":
			return m, tea.Quit
		case "r":
			m.loading = true
			return m, loadFilesCmd
		case "left":
			if m.activeTab > 0 {
				m.activeTab--
				m.updateTable()
			}
		case "right":
			if m.activeTab < len(m.providers)-1 {
				m.activeTab++
				m.updateTable()
			}
		case "down":
			m.table.MoveDown(1)
		case "up":
			m.table.MoveUp(1)
		}
	}

	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

// funzione per aggiornare la tabella filtrando per provider
func (m *model) updateTable() {
	if len(m.providers) == 0 {
		return
	}
	activeProvider := m.providers[m.activeTab]

	columns := []table.Column{
		{Title: "File", Width: 25},
		{Title: "Date", Width: 10},
		{Title: "Time", Width: 8},
		{Title: "Rows", Width: 6},
		{Title: "Cols", Width: 6},
		{Title: "Modified", Width: 16},
	}

	rows := []table.Row{}
	for _, f := range m.files {
		if f.ProviderCode != activeProvider {
			continue
		}
		rows = append(rows, table.Row{
			truncate(f.FileName, 25),
			f.AsOfDate.Format("2006-01-02"),
			formatTimePtr(f.AsOfTime),
			fmt.Sprintf("%d", f.NumRows),
			fmt.Sprintf("%d", f.NumColumns),
			f.FileModified.Format("2006-01-02 15:04"),
		})
	}

	m.table = table.New(
		table.WithColumns(columns),
		table.WithRows(rows),
		table.WithFocused(true),
	)
}

// View
func (m model) View() string {
	header := "📁 Files Monitor"

	if m.loading {
		return header + "\n\nLoading..."
	}

	if m.err != nil {
		return header + fmt.Sprintf("\n\nError: %v", m.err)
	}

	// tab superiore
	tabLine := ""
	for i, p := range m.providers {
		if i == m.activeTab {
			tabLine += fmt.Sprintf("[ %s ] ", p)
		} else {
			tabLine += fmt.Sprintf("  %s   ", p)
		}
	}

	info := fmt.Sprintf("\nQuery: %v | Total Rows: %d | Active Provider: %s\n\n", m.queryDur, len(m.files), m.providers[m.activeTab])

	return header + "\n" + tabLine + info + m.table.View() + "\n\n←/→ switch tab • ↑/↓ navigate • r refresh • q quit"
}