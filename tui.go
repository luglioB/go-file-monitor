package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/table"
	etTable "github.com/evertras/bubble-table/table"
)

type viewMode int

const (
	viewFiles viewMode = iota
	viewRawData
)

type RawRecord map[string]interface{}

type rawDataTable struct {
	table   etTable.Model
	records []RawRecord
	keys    []string
}

type model struct {
	files     []FileRecord
	providers []Provider
	activeTab int
	table     table.Model
	page, pageSize, total int
	loading  bool
	err      error
	queryDur time.Duration
	mode     viewMode

	selectedFileID   int64
	selectedFileDate time.Time
	rawDataTable     rawDataTable
	rawPage, rawPageSize, rawTotal int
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

type rawDataMsg struct {
	rows     []string
	total    int
	err      error
	duration time.Duration
}

func initialModel() model {
	return model{
		files:      []FileRecord{},
		providers:  []Provider{},
		activeTab:  0,
		page:       0,
		pageSize:   10,
		rawPage:    0,
		rawPageSize: 20,
		loading:    true,
		mode:       viewFiles,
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

func loadRawDataCmd(fileID int64, asOfDate time.Time, page int, pageSize int) tea.Cmd {
	return func() tea.Msg {
		start := time.Now()
		conn, err := connectDB()
		if err != nil {
			return rawDataMsg{err: err}
		}
		defer conn.Close(context.Background())
		offset := page * pageSize
		rows, total, err := fetchRawData(conn, fileID, asOfDate, pageSize, offset)
		return rawDataMsg{
			rows:     rows,
			total:    total,
			err:      err,
			duration: time.Since(start),
		}
	}
}

func (m *model) updateTable() {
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

func (m *model) updateRawDataTable(rows []string) {
	records := []RawRecord{}
	keysMap := map[string]struct{}{}
	for _, r := range rows {
		var rec RawRecord
		json.Unmarshal([]byte(r), &rec)
		records = append(records, rec)
		for k := range rec {
			keysMap[k] = struct{}{}
		}
	}

	keys := make([]string, 0, len(keysMap))
	for k := range keysMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	columns := []etTable.Column{}
	for _, k := range keys {
		columns = append(columns, etTable.NewColumn(k, k, 15))
	}

	tableRows := []etTable.Row{}
	for _, rec := range records {
		rowData := etTable.RowData{}
		for _, k := range keys {
			if val, ok := rec[k]; ok {
				rowData[k] = fmt.Sprintf("%v", val)
			} else {
				rowData[k] = "-"
			}
		}
		tableRows = append(tableRows, etTable.NewRow(rowData))
	}

	m.rawDataTable = rawDataTable{
		table: etTable.New(columns).
			WithRows(tableRows),
		records: records,
		keys:    keys,
	}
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
	case rawDataMsg:
		m.loading = false
		m.err = msg.err
		m.rawTotal = msg.total
		m.updateRawDataTable(msg.rows)
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "r":
			m.loading = true
			if m.mode == viewFiles {
				return m, m.reload()
			} else {
				return m, loadRawDataCmd(m.selectedFileID, m.selectedFileDate, m.rawPage, m.rawPageSize)
			}
		case "left", "right":
			if m.mode == viewFiles {
				if msg.String() == "left" && m.activeTab > 0 {
					m.activeTab--
					m.page = 0
					m.loading = true
					return m, m.reload()
				}
				if msg.String() == "right" && m.activeTab < len(m.providers)-1 {
					m.activeTab++
					m.page = 0
					m.loading = true
					return m, m.reload()
				}
			}
		case "shift+left", "shift+right", "up", "down":
			var cmd tea.Cmd
			if m.mode == viewFiles {
				m.table, cmd = m.table.Update(msg)
			}
			return m, cmd
		case "enter":
			if m.mode == viewFiles {
				idx := m.table.Cursor()
				if idx >= 0 && idx < len(m.files) {
					m.selectedFileID = m.files[idx].ID
					m.selectedFileDate = m.files[idx].AsOfDate
					m.mode = viewRawData
					m.rawPage = 0
					m.loading = true
					return m, loadRawDataCmd(m.selectedFileID, m.selectedFileDate, 0, m.rawPageSize)
				}
			}
		case "esc":
			if m.mode == viewRawData {
				m.mode = viewFiles
				return m, nil
			}
		case "p":
			if m.mode == viewFiles && m.page > 0 {
				m.page--
				m.loading = true
				return m, m.reload()
			}
			if m.mode == viewRawData && m.rawPage > 0 {
				m.rawPage--
				m.loading = true
				return m, loadRawDataCmd(m.selectedFileID, m.selectedFileDate, m.rawPage, m.rawPageSize)
			}
		case "n":
			if m.mode == viewFiles && (m.page+1)*m.pageSize < m.total {
				m.page++
				m.loading = true
				return m, m.reload()
			}
			if m.mode == viewRawData && (m.rawPage+1)*m.rawPageSize < m.rawTotal {
				m.rawPage++
				m.loading = true
				return m, loadRawDataCmd(m.selectedFileID, m.selectedFileDate, m.rawPage, m.rawPageSize)
			}
		}
	}

	var cmd tea.Cmd
	if m.mode == viewFiles {
		m.table, cmd = m.table.Update(msg)
	} else if m.mode == viewRawData {
		m.rawDataTable.table, cmd = m.rawDataTable.table.Update(msg)
	}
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
	if m.mode == viewRawData {
		totalPages := (m.rawTotal + m.rawPageSize - 1) / m.rawPageSize
		info := fmt.Sprintf("\nPage %d/%d | Total: %d\n", m.rawPage+1, totalPages, m.rawTotal)
		return header + m.rawDataTable.table.View() + info + "\n\nesc back • n/p page • ↑/↓ navigate • shift+←/→ scroll"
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
	info := fmt.Sprintf("\nQuery: %v | Page %d/%d | Total: %d\n\n", m.queryDur, m.page+1, totalPages, m.total)
	return header + tabLine + info + m.table.View() + "\n\n←/→ tab • n/p page • ↑/↓ navigate • r refresh • q quit • enter view file"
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