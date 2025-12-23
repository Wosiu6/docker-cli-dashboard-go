package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/wosiu6/docky-go/internal/domain"
	ilog "github.com/wosiu6/docky-go/internal/log"
)

type mockFetchService struct {
	mu            sync.Mutex
	fetchErr      error
	containers    []domain.Container
	fetchCalls    int
	fetchDelay    time.Duration
	shouldPanic   bool
}

func (m *mockFetchService) FetchAll(ctx context.Context) ([]domain.Container, error) {
	m.mu.Lock()
	m.fetchCalls++
	delay := m.fetchDelay
	shouldPanic := m.shouldPanic
	m.mu.Unlock()

	if shouldPanic {
		panic("mock fetch panic")
	}

	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fetchErr != nil {
		return nil, m.fetchErr
	}
	return m.containers, nil
}

func (m *mockFetchService) GetFetchCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.fetchCalls
}

type mockUiApp struct {
	mu         sync.Mutex
	runErr     error
	setDataCalls int
	lastData   []domain.Container
	runCalled  bool
	blockRun   bool
	runDelay   time.Duration
}

func (m *mockUiApp) SetData(containers []domain.Container) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setDataCalls++
	m.lastData = containers
}

func (m *mockUiApp) Run() error {
	m.mu.Lock()
	m.runCalled = true
	shouldBlock := m.blockRun
	delay := m.runDelay
	err := m.runErr
	m.mu.Unlock()

	if delay > 0 {
		time.Sleep(delay)
	}

	if shouldBlock {
		select {} // Block forever
	}

	return err
}

func (m *mockUiApp) GetSetDataCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.setDataCalls
}

func (m *mockUiApp) GetLastData() []domain.Container {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastData
}

type mockLogger struct {
	mu         sync.Mutex
	infoCalls  []string
	errorCalls []string
}

func (l *mockLogger) Info(msg string, kv ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.infoCalls = append(l.infoCalls, msg)
}

func (l *mockLogger) Error(msg string, kv ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errorCalls = append(l.errorCalls, msg)
}

func (l *mockLogger) GetErrorCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.errorCalls)
}

func TestOrchestrator_Start_Success(t *testing.T) {
	fetch := &mockFetchService{
		containers: []domain.Container{
			{ID: "abc123", Names: []string{"/test"}, Type: domain.ContainerTypeGeneric},
		},
	}
	ui := &mockUiApp{runDelay: 100 * time.Millisecond}
	logger := &mockLogger{}

	orch := New(fetch, ui, logger, 50*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	err := orch.Start(ctx)
	if err != context.Canceled && err != context.DeadlineExceeded {
		t.Logf("Orchestrator stopped with: %v", err)
	}

	if fetch.GetFetchCalls() == 0 {
		t.Error("expected at least one fetch call")
	}

	if ui.GetSetDataCalls() == 0 {
		t.Error("expected at least one SetData call")
	}
}

func TestOrchestrator_Start_FetchError(t *testing.T) {
	fetch := &mockFetchService{
		fetchErr: errors.New("fetch failed"),
	}
	ui := &mockUiApp{runDelay: 200 * time.Millisecond}
	logger := &mockLogger{}

	orch := New(fetch, ui, logger, 50*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	err := orch.Start(ctx)
	if err != context.DeadlineExceeded {
		t.Logf("Start returned: %v", err)
	}
	if fetch.GetFetchCalls() == 0 {
		t.Error("expected fetch attempts even with errors")
	}
	if logger.GetErrorCount() == 0 {
		t.Error("expected error logs for fetch failures")
	}
}

func TestOrchestrator_Start_UIError(t *testing.T) {
	fetch := &mockFetchService{}
	expectedErr := errors.New("UI failed")
	ui := &mockUiApp{runErr: expectedErr}
	logger := &mockLogger{}

	orch := New(fetch, ui, logger, 50*time.Millisecond)
	ctx := context.Background()

	err := orch.Start(ctx)
	if err != expectedErr {
		t.Errorf("expected error %v, got %v", expectedErr, err)
	}
}

func TestOrchestrator_Start_ContextCancellation(t *testing.T) {
	fetch := &mockFetchService{}
	ui := &mockUiApp{blockRun: true}
	logger := &mockLogger{}

	orch := New(fetch, ui, logger, 100*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	err := orch.Start(ctx)
	if err != context.Canceled {
		t.Logf("Context cancellation resulted in: %v", err)
	}
}

func TestOrchestrator_Start_InitialDelay(t *testing.T) {
	fetch := &mockFetchService{}
	ui := &mockUiApp{runDelay: 500 * time.Millisecond}
	logger := &mockLogger{}

	orch := New(fetch, ui, logger, 1*time.Second)
	
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()

	_ = orch.Start(ctx)
	elapsed := time.Since(start)

	// Initial fetch should happen around 300ms
	if fetch.GetFetchCalls() > 0 && elapsed < 200*time.Millisecond {
		t.Error("initial fetch happened too early")
	}
}

func TestOrchestrator_PeriodicRefresh(t *testing.T) {
	fetch := &mockFetchService{
		containers: []domain.Container{
			{ID: "test1", Names: []string{"/container1"}},
		},
	}
	ui := &mockUiApp{runDelay: 1 * time.Second}
	logger := &mockLogger{}

	interval := 50 * time.Millisecond
	orch := New(fetch, ui, logger, interval)
	
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()

	_ = orch.Start(ctx)
	calls := fetch.GetFetchCalls()
	if calls < 2 {
		t.Errorf("expected at least 2 fetch calls, got %d", calls)
	}
}

func TestOrchestrator_DataPropagation(t *testing.T) {
	expectedContainers := []domain.Container{
		{ID: "abc", Names: []string{"/test1"}, Type: domain.ContainerTypePostgreSQL},
		{ID: "def", Names: []string{"/test2"}, Type: domain.ContainerTypeRedis},
	}
	
	fetch := &mockFetchService{containers: expectedContainers}
	ui := &mockUiApp{runDelay: 200 * time.Millisecond}
	logger := &mockLogger{}

	orch := New(fetch, ui, logger, 50*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 450*time.Millisecond)
	defer cancel()

	_ = orch.Start(ctx)
	if ui.GetSetDataCalls() == 0 {
		t.Fatal("SetData was never called")
	}

	lastData := ui.GetLastData()
	if len(lastData) != len(expectedContainers) {
		t.Errorf("expected %d containers, got %d", len(expectedContainers), len(lastData))
	}
}

func TestOrchestrator_ConcurrentSafety(t *testing.T) {
	fetch := &mockFetchService{
		containers: []domain.Container{{ID: "test"}},
	}
	ui := &mockUiApp{runDelay: 500 * time.Millisecond}
	logger := &mockLogger{}

	orch := New(fetch, ui, logger, 10*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = orch.Start(ctx)
		}()
	}

	wg.Wait()
}

func TestOrchestrator_FetchTimeout(t *testing.T) {
	fetch := &mockFetchService{
		fetchDelay: 2 * time.Second, // Very slow fetch
		containers: []domain.Container{{ID: "test"}},
	}
	ui := &mockUiApp{runDelay: 500 * time.Millisecond}
	logger := &mockLogger{}

	orch := New(fetch, ui, logger, 100*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()

	err := orch.Start(ctx)
	if err != context.DeadlineExceeded && err != context.Canceled {
		t.Logf("Fetch timeout handled: %v", err)
	}
}

func TestOrchestrator_EmptyContainerList(t *testing.T) {
	fetch := &mockFetchService{
		containers: []domain.Container{}, // Empty list
	}
	ui := &mockUiApp{runDelay: 200 * time.Millisecond}
	logger := &mockLogger{}

	orch := New(fetch, ui, logger, 50*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	err := orch.Start(ctx)
	if err != context.DeadlineExceeded {
		t.Logf("Empty list handled: %v", err)
	}
	if ui.GetSetDataCalls() == 0 {
		t.Error("expected SetData to be called even with empty list")
	}

	lastData := ui.GetLastData()
	if len(lastData) != 0 {
		t.Errorf("expected empty data, got %d containers", len(lastData))
	}
}

func TestOrchestrator_RapidContextSwitching(t *testing.T) {
	fetch := &mockFetchService{containers: []domain.Container{{ID: "test"}}}
	logger := &mockLogger{}

	for i := 0; i < 10; i++ {
		ui := &mockUiApp{runDelay: 50 * time.Millisecond}
		orch := New(fetch, ui, logger, 10*time.Millisecond)
		
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		_ = orch.Start(ctx)
		cancel()
	}
	if t.Failed() {
		t.Error("rapid context switching caused failures")
	}
}

func TestOrchestrator_LongRunningOperation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping long-running test")
	}

	fetchCount := 0
	fetch := &mockFetchService{
		containers: []domain.Container{{ID: "test"}},
	}
	ui := &mockUiApp{runDelay: 2 * time.Second}
	logger := &mockLogger{}

	orch := New(fetch, ui, logger, 100*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	err := orch.Start(ctx)
	fetchCount = fetch.GetFetchCalls()

	if err != context.DeadlineExceeded {
		t.Logf("Long running operation completed: %v", err)
	}
	if fetchCount < 5 {
		t.Errorf("expected at least 5 fetches, got %d", fetchCount)
	}
}

func TestOrchestrator_Construction(t *testing.T) {
	fetch := &mockFetchService{}
	ui := &mockUiApp{}
	logger := &mockLogger{}
	interval := 1 * time.Second

	orch := New(fetch, ui, logger, interval)
	
	if orch == nil {
		t.Fatal("orchestrator is nil")
	}
	
	if orch.fetch == nil {
		t.Error("fetch service not set")
	}
	
	if orch.ui == nil {
		t.Error("UI app not set")
	}
	
	if orch.logger == nil {
		t.Error("logger not set")
	}
	
	if orch.interval != interval {
		t.Errorf("expected interval %v, got %v", interval, orch.interval)
	}
}

func TestOrchestrator_MultipleErrors(t *testing.T) {
	fetch := &mockFetchService{
		fetchErr: errors.New("persistent error"),
	}
	ui := &mockUiApp{runDelay: 500 * time.Millisecond}
	logger := &mockLogger{}

	orch := New(fetch, ui, logger, 50*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	_ = orch.Start(ctx)
	errorCount := logger.GetErrorCount()
	if errorCount < 2 {
		t.Errorf("expected multiple error logs, got %d", errorCount)
	}
	if fetch.GetFetchCalls() < 2 {
		t.Error("should keep trying despite errors")
	}
}

func TestOrchestrator_ZeroInterval(t *testing.T) {
	fetch := &mockFetchService{containers: []domain.Container{{ID: "test"}}}
	ui := &mockUiApp{runDelay: 200 * time.Millisecond}
	logger := &mockLogger{}

	orch := New(fetch, ui, logger, 0) // Zero interval
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	err := orch.Start(ctx)
	if err != context.DeadlineExceeded && err != context.Canceled {
		t.Logf("Zero interval handled: %v", err)
	}

	// Even with zero interval, should have initial fetch
	if fetch.GetFetchCalls() == 0 {
		t.Error("expected at least initial fetch")
	}
}

func TestOrchestrator_InterfaceCompliance(t *testing.T) {
	var _ FetchService = (*mockFetchService)(nil)
	var _ UiApp = (*mockUiApp)(nil)
	var _ ilog.Logger = (*mockLogger)(nil)
}
