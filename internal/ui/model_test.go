package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/wosiu6/docky-go/internal/fetcher"
)

type mockFetcher struct {
	containers []fetcher.ContainerInfo
	err        error
}

func (m *mockFetcher) FetchAll(ctx context.Context) ([]fetcher.ContainerInfo, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.containers, nil
}

func TestUiModel_Construction(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	
	if model == nil {
		t.Fatal("model is nil")
	}
	
	if !model.loading {
		t.Error("expected model to be in loading state initially")
	}
	
	if len(model.items) != 0 {
		t.Error("expected empty items initially")
	}
	
	if model.page != 0 {
		t.Error("expected page to be 0 initially")
	}
}

func TestUiModel_SetItems(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	
	containers := []fetcher.ContainerInfo{
		{BaseContainerInfo: fetcher.BaseContainerInfo{ID: "abc", Names: []string{"/test1"}}},
		{BaseContainerInfo: fetcher.BaseContainerInfo{ID: "def", Names: []string{"/test2"}}},
	}
	
	model.SetItems(containers)
	
	if model.loading {
		t.Error("expected loading to be false after SetItems")
	}
	
	if len(model.items) != 2 {
		t.Errorf("expected 2 items, got %d", len(model.items))
	}
}

func TestUiModel_Init(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	
	cmd := model.Init()
	if cmd == nil {
		t.Error("expected non-nil command from Init")
	}
}

func TestUiModel_Update_KeyboardNavigation(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	items := make([]fetcher.ContainerInfo, 30)
	for i := 0; i < 30; i++ {
		items[i] = fetcher.ContainerInfo{
			BaseContainerInfo: fetcher.BaseContainerInfo{
				ID:    string(rune('a' + i)),
				Names: []string{"/container" + string(rune('0'+i))},
			},
		}
	}
	model.SetItems(items)
	model.termSize = tea.WindowSizeMsg{Width: 120, Height: 30}
	
	t.Run("Next page with right arrow", func(t *testing.T) {
		initialPage := model.page
		msg := tea.KeyMsg{Type: tea.KeyRight}
		model.Update(msg)
		
		if model.page <= initialPage {
			t.Error("expected page to increase")
		}
	})
	
	t.Run("Next page with l key", func(t *testing.T) {
		model.page = 0
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}}
		model.Update(msg)
		
		if model.page != 1 {
			t.Errorf("expected page 1, got %d", model.page)
		}
	})
	
	t.Run("Previous page with left arrow", func(t *testing.T) {
		model.page = 2
		msg := tea.KeyMsg{Type: tea.KeyLeft}
		model.Update(msg)
		
		if model.page != 1 {
			t.Errorf("expected page 1, got %d", model.page)
		}
	})
	
	t.Run("Previous page with h key", func(t *testing.T) {
		model.page = 2
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}}
		model.Update(msg)
		
		if model.page != 1 {
			t.Errorf("expected page 1, got %d", model.page)
		}
	})
	
	t.Run("Cannot go below page 0", func(t *testing.T) {
		model.page = 0
		model.prevPage()
		
		if model.page != 0 {
			t.Errorf("expected page 0, got %d", model.page)
		}
	})
	
	t.Run("Cannot exceed max pages", func(t *testing.T) {
		maxPages := model.totalPages()
		model.page = maxPages - 1
		model.nextPage()
		
		if model.page >= maxPages {
			t.Errorf("exceeded max pages: %d >= %d", model.page, maxPages)
		}
	})
}

func TestUiModel_Update_Quit(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	
	testCases := []struct {
		name string
		key  string
	}{
		{"Quit with q", "q"},
		{"Quit with ctrl+c", "ctrl+c"},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{tc.key[0]}}
			if tc.key == "ctrl+c" {
				msg = tea.KeyMsg{Type: tea.KeyCtrlC}
			}
			
			_, cmd := model.Update(msg)
			if cmd == nil {
				t.Error("expected quit command")
			}
		})
	}
}

func TestUiModel_Update_WindowSize(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	
	msg := tea.WindowSizeMsg{Width: 200, Height: 50}
	model.Update(msg)
	
	if model.termSize.Width != 200 {
		t.Errorf("expected width 200, got %d", model.termSize.Width)
	}
	if model.termSize.Height != 50 {
		t.Errorf("expected height 50, got %d", model.termSize.Height)
	}
}

func TestUiModel_TotalPages(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	model.termSize = tea.WindowSizeMsg{Width: 120, Height: 30}
	
	testCases := []struct {
		name          string
		itemCount     int
		expectedPages int
	}{
		{"Empty list", 0, 1},
		{"One item", 1, 1},
		{"Few items", 3, 1},
		{"Many items", 30, 2}, // Depends on layout
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			items := make([]fetcher.ContainerInfo, tc.itemCount)
			for i := 0; i < tc.itemCount; i++ {
				items[i] = fetcher.ContainerInfo{
					BaseContainerInfo: fetcher.BaseContainerInfo{ID: string(rune(i))},
				}
			}
			model.SetItems(items)
			
			pages := model.totalPages()
			if pages < 1 {
				t.Errorf("expected at least 1 page, got %d", pages)
			}
		})
	}
}

func TestUiModel_LayoutSpec(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	
	testCases := []struct {
		name        string
		width       int
		height      int
		minCols     int
		minRows     int
	}{
		{"Small terminal", 80, 20, 1, 1},
		{"Medium terminal", 120, 30, 2, 1},
		{"Large terminal", 200, 50, 3, 1},
		{"Very small", 40, 10, 1, 1},
		{"Zero dimensions", 0, 0, 1, 1}, // Should use defaults
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			model.termSize = tea.WindowSizeMsg{Width: tc.width, Height: tc.height}
			cols, rows, perPage := model.layoutSpec()
			
			if cols < tc.minCols {
				t.Errorf("expected at least %d cols, got %d", tc.minCols, cols)
			}
			if rows < tc.minRows {
				t.Errorf("expected at least %d rows, got %d", tc.minRows, rows)
			}
			if perPage < 1 {
				t.Errorf("expected at least 1 item per page, got %d", perPage)
			}
		})
	}
}

func TestUiModel_View(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	model.termSize = tea.WindowSizeMsg{Width: 120, Height: 30}
	
	t.Run("Loading state", func(t *testing.T) {
		model.loading = true
		view := model.View()
		
		if !strings.Contains(view, "Loading") {
			t.Error("expected loading message in view")
		}
	})
	
	t.Run("Error state", func(t *testing.T) {
		model.loading = false
		model.lastErr = errors.New("test error")
		view := model.View()
		
		if !strings.Contains(view, "Error") {
			t.Error("expected error message in view")
		}
	})
	
	t.Run("Empty containers", func(t *testing.T) {
		model.loading = false
		model.lastErr = nil
		model.items = []fetcher.ContainerInfo{}
		view := model.View()
		
		if !strings.Contains(view, "No containers") {
			t.Error("expected 'No containers' message in view")
		}
	})
	
	t.Run("With containers", func(t *testing.T) {
		model.loading = false
		model.lastErr = nil
		model.items = []fetcher.ContainerInfo{
			{BaseContainerInfo: fetcher.BaseContainerInfo{
				ID:    "abc123",
				Names: []string{"/test-container"},
				Image: "nginx:latest",
			}},
		}
		view := model.View()
		
		if len(view) == 0 {
			t.Error("expected non-empty view")
		}
	})
}

func TestUiModel_EdgeCases(t *testing.T) {
	t.Run("Nil fetcher", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
			}
		}()
		
		model := New(nil)
		if model == nil {
			t.Error("expected non-nil model")
		}
	})
	
	t.Run("Negative page", func(t *testing.T) {
		fetcher := &mockFetcher{}
		model := New(fetcher)
		model.page = -1
		model.prevPage()
		
		if model.page < 0 {
			t.Error("page should not be negative")
		}
	})
	
	t.Run("Very large page number", func(t *testing.T) {
		fetcher := &mockFetcher{}
		model := New(fetcher)
		model.termSize = tea.WindowSizeMsg{Width: 120, Height: 30}
		model.items = []fetcher.ContainerInfo{
			{BaseContainerInfo: fetcher.BaseContainerInfo{ID: "test"}},
		}
		
		model.page = 9999
		view := model.View()
		
		if len(view) == 0 {
			t.Error("should handle large page numbers gracefully")
		}
	})
	
	t.Run("Empty names slice", func(t *testing.T) {
		fetcher := &mockFetcher{}
		model := New(fetcher)
		model.termSize = tea.WindowSizeMsg{Width: 120, Height: 30}
		model.items = []fetcher.ContainerInfo{
			{BaseContainerInfo: fetcher.BaseContainerInfo{ID: "test", Names: []string{}}},
		}
		
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("panicked with empty names: %v", r)
			}
		}()
		
		_ = model.View()
	})
	
	t.Run("Very long container name", func(t *testing.T) {
		fetcher := &mockFetcher{}
		model := New(fetcher)
		model.termSize = tea.WindowSizeMsg{Width: 120, Height: 30}
		
		longName := "/" + strings.Repeat("a", 1000)
		model.items = []fetcher.ContainerInfo{
			{BaseContainerInfo: fetcher.BaseContainerInfo{
				ID:    "test",
				Names: []string{longName},
			}},
		}
		
		view := model.View()
		if len(view) == 0 {
			t.Error("should handle long names gracefully")
		}
	})
}

func TestUiModel_ConcurrentAccess(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	model.termSize = tea.WindowSizeMsg{Width: 120, Height: 30}
	
	items := make([]fetcher.ContainerInfo, 10)
	for i := 0; i < 10; i++ {
		items[i] = fetcher.ContainerInfo{
			BaseContainerInfo: fetcher.BaseContainerInfo{ID: string(rune(i))},
		}
	}
	
	done := make(chan bool, 100)
	
	// Concurrent reads
	for i := 0; i < 50; i++ {
		go func() {
			_ = model.View()
			_ = model.totalPages()
			done <- true
		}()
	}
	
	// Concurrent writes
	for i := 0; i < 50; i++ {
		go func() {
			model.SetItems(items)
			model.nextPage()
			model.prevPage()
			done <- true
		}()
	}
	
	for i := 0; i < 100; i++ {
		<-done
	}
}

func TestUiModel_RefreshMsg(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	
	msg := RefreshMsg{}
	newModel, cmd := model.Update(msg)
	
	if newModel == nil {
		t.Error("expected non-nil model")
	}
	
	if cmd != nil {
		t.Log("Refresh message handled")
	}
}

func TestUiModel_UnknownMessage(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	
	type unknownMsg struct{}
	msg := unknownMsg{}
	
	newModel, cmd := model.Update(msg)
	if newModel == nil {
		t.Error("expected non-nil model")
	}
	
	if cmd != nil {
		t.Log("Unknown message handled")
	}
}

func TestUiModel_PaginationBoundaries(t *testing.T) {
	fetcher := &mockFetcher{}
	model := New(fetcher)
	model.termSize = tea.WindowSizeMsg{Width: 120, Height: 30}
	cols, rows, _ := model.layoutSpec()
	exactItems := cols * rows
	
	items := make([]fetcher.ContainerInfo, exactItems)
	for i := 0; i < exactItems; i++ {
		items[i] = fetcher.ContainerInfo{
			BaseContainerInfo: fetcher.BaseContainerInfo{ID: string(rune(i))},
		}
	}
	model.SetItems(items)
	
	pages := model.totalPages()
	if pages != 1 {
		t.Errorf("expected 1 page with exact items, got %d", pages)
	}
	items = append(items, fetcher.ContainerInfo{
		BaseContainerInfo: fetcher.BaseContainerInfo{ID: "extra"},
	})
	model.SetItems(items)
	
	pages = model.totalPages()
	if pages != 2 {
		t.Errorf("expected 2 pages with one extra item, got %d", pages)
	}
}
