package main

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/table"
)

type model struct {
	files []FileRecord

	providers []Provider
	activeTab int

	table table.Model

	page     int
	pageSize int
	total    int

	loading  bool
	err      error
	queryDur time.Duration
}

type filesMsg struct {
	files    []FileRecord
	total    int
	duration time.Duration
	err      error
}

type providersMsg struct {
	providers []Provider
	err       error
}

func initialModel() model {
	return model{
		files:     []FileRecord{},
		providers: []Provider{},
		activeTab: 0,
		page:      0,
		pageSize:  10,
		loading:   true,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(
		loadProvidersCmd(),
		loadFilesCmd("", 0, m.pageSize),
	)
}

func loadProvidersCmd() tea.Cmd {
	return func() tea.Msg {
		conn, err := connectDB()
		if err != nil {
			return providersMsg{err: err}
		}
		defer conn.Close(context.Background())

		providers, err := fetchProviders(conn)
		if err != nil {
			return providersMsg{err: err}
		}

		return providersMsg{providers: providers}
	}
}

func loadFilesCmd(provider string, page int, pageSize int) tea.Cmd {
	return func() tea.Msg {
		start := time.Now()

		conn, err := connectDB()
		if err != nil {
			return filesMsg{err: err}
		}
		defer conn.Close(context.Background())

		offset := page * pageSize

		files, total, err := fetchFiles(conn, provider, pageSize, offset)

		return filesMsg{
			files:    files,
			total:    total,
			duration: time.Since(start),
			err:      err,
		}
	}
}

func (m *model) updateTable() {
	columns := []table.Column{
		{Title: "File", Width: 80},
		{Title: "Date", Width: 10},
		{Title: "Time", Width: 8},
		{Title: "Rows", Width: 6},
		{Title: "Cols", Width: 6},
		{Title: "Modified", Width: 16},
	}

	rows := []table.Row{}
	for _, f := range m.files {
		rows = append(rows, table.Row{
			truncate(f.FileName, 80),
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

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case providersMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.providers = msg.providers
		return m, nil

	case filesMsg:
		m.loading = false
		m.err = msg.err
		m.files = msg.files
		m.total = msg.total
		m.queryDur = msg.duration
		m.updateTable()
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {

		case "q":
			return m, tea.Quit

		case "r":
			m.loading = true
			return m, m.reload()

		case "left":
			if m.activeTab > 0 {
				m.activeTab--
				m.page = 0
				m.loading = true
				return m, m.reload()
			}

		case "right":
			if m.activeTab < len(m.providers)-1 {
				m.activeTab++
				m.page = 0
				m.loading = true
				return m, m.reload()
			}

		case "p":
			if m.page > 0 {
				m.page--
				m.loading = true
				return m, m.reload()
			}

		case "n":
			if (m.page+1)*m.pageSize < m.total {
				m.page++
				m.loading = true
				return m, m.reload()
			}

		case "up":
			m.table.MoveUp(1)

		case "down":
			m.table.MoveDown(1)
		}
	}

	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

func (m model) reload() tea.Cmd {
	provider := ""
	if len(m.providers) > 0 {
		provider = m.providers[m.activeTab].Code
	}
	return loadFilesCmd(provider, m.page, m.pageSize)
}

func (m model) View() string {
	header := "📁 Files Monitor\n"

	if m.loading {
		return header + "\nLoading..."
	}

	if m.err != nil {
		return header + fmt.Sprintf("\nError: %v", m.err)
	}

	tabLine := ""
	for i, p := range m.providers {
		if i == m.activeTab {
			tabLine += fmt.Sprintf("[ %s ] ", p.DisplayName)
		} else {
			tabLine += fmt.Sprintf("  %s   ", p.DisplayName)
		}
	}

	totalPages := 1
	if m.total > 0 {
		totalPages = (m.total + m.pageSize - 1) / m.pageSize
	}

	info := fmt.Sprintf(
		"\nQuery: %v | Page %d/%d | Total: %d\n\n",
		m.queryDur,
		m.page+1,
		totalPages,
		m.total,
	)

	return header +
		tabLine +
		info +
		m.table.View() +
		"\n\n←/→ tab • n/p page • ↑/↓ navigate • r refresh • q quit"
}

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