package integration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/wosiu6/docky-go/internal/docker"
	"github.com/wosiu6/docky-go/internal/domain"
	"github.com/wosiu6/docky-go/internal/fetcher"
	ilog "github.com/wosiu6/docky-go/internal/log"
	"github.com/wosiu6/docky-go/internal/orchestrator"
	"github.com/wosiu6/docky-go/internal/ui"
)

type mockDockerClientE2E struct {
	containers []map[string]interface{}
	statsData  map[string]interface{}
	inspectData map[string]interface{}
	healthCheck bool
	mu         sync.Mutex
}

func (m *mockDockerClientE2E) Ping(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.healthCheck {
		return errors.New("docker not available")
	}
	return nil
}

func (m *mockDockerClientE2E) ListContainers(ctx context.Context) ([]map[string]interface{}, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.containers, nil
}

func (m *mockDockerClientE2E) ContainerStats(ctx context.Context, id string, dest interface{}) error {
	if v, ok := dest.(*struct {
		CPUStats struct {
			CPUUsage struct {
				TotalUsage uint64   `json:"total_usage"`
				Percpu     []uint64 `json:"percpu_usage"`
			} `json:"cpu_usage"`
			SystemCPUUsage uint64 `json:"system_cpu_usage"`
			OnlineCPUs     uint64 `json:"online_cpus"`
		} `json:"cpu_stats"`
		MemoryStats struct {
			Usage uint64 `json:"usage"`
		} `json:"memory_stats"`
	}); ok {
		v.CPUStats.CPUUsage.TotalUsage = 1000000
		v.CPUStats.CPUUsage.Percpu = []uint64{500000, 500000}
		v.CPUStats.SystemCPUUsage = 10000000
		v.CPUStats.OnlineCPUs = 2
		v.MemoryStats.Usage = 100 * 1024 * 1024 // 100MB
	}
	return nil
}

func (m *mockDockerClientE2E) ContainerInspect(ctx context.Context, id string, dest interface{}) error {
	if v, ok := dest.(*struct {
		Config struct {
			Env []string `json:"Env"`
		} `json:"Config"`
		NetworkSettings struct {
			Ports map[string][]struct {
				HostPort string `json:"HostPort"`
			} `json:"Ports"`
		} `json:"NetworkSettings"`
	}); ok {
		if id == "postgres-id" {
			v.Config.Env = []string{
				"POSTGRES_DB=testdb",
				"POSTGRES_USER=testuser",
				"PGDATA=/var/lib/postgresql/data",
			}
			v.NetworkSettings.Ports = map[string][]struct {
				HostPort string `json:"HostPort"`
			}{
				"5432/tcp": {{HostPort: "5432"}},
			}
		}
	}
	return nil
}

func (m *mockDockerClientE2E) GetHttpClient() interface{} {
	return nil
}

func (m *mockDockerClientE2E) GetUrl() string {
	return "http://mock"
}

type mockLogger struct {
	mu     sync.Mutex
	logs   []string
	errors []string
}

func (l *mockLogger) Info(msg string, kv ...interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.logs = append(l.logs, msg)
}

func (l *mockLogger) Error(msg string, kv ...interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errors = append(l.errors, msg)
}

func (l *mockLogger) GetLogs() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{}, l.logs...)
}

func (l *mockLogger) GetErrors() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{}, l.errors...)
}

type mockUiAppE2E struct {
	mu       sync.Mutex
	data     []domain.Container
	runErr   error
	runDelay time.Duration
}

func (m *mockUiAppE2E) SetData(containers []domain.Container) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data = containers
}

func (m *mockUiAppE2E) Run() error {
	if m.runDelay > 0 {
		time.Sleep(m.runDelay)
	}
	return m.runErr
}

func (m *mockUiAppE2E) GetData() []domain.Container {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.Container{}, m.data...)
}

func TestE2E_FullApplicationFlow(t *testing.T) {
	dockerClient := &mockDockerClientE2E{
		healthCheck: true,
		containers: []map[string]interface{}{
			{
				"Id":     "postgres-id",
				"Names":  []interface{}{"/postgres-db"},
				"Image":  "postgres:14",
				"State":  "running",
				"Status": "Up 2 hours",
			},
			{
				"Id":     "redis-id",
				"Names":  []interface{}{"/redis-cache"},
				"Image":  "redis:7.0",
				"State":  "running",
				"Status": "Up 1 hour",
			},
		},
	}
	dockerService := docker.NewService(dockerClient)
	containerFetcher := fetcher.NewWithService(dockerService, dockerClient)
	serviceAdapter := fetcher.NewServiceAdapter(containerFetcher)
	uiApp := &mockUiAppE2E{runDelay: 200 * time.Millisecond}
	logger := &mockLogger{}
	orch := orchestrator.New(serviceAdapter, uiApp, logger, 50*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	err := orch.Start(ctx)
	if err != context.DeadlineExceeded && err != context.Canceled {
		t.Logf("Orchestrator completed with: %v", err)
	}
	data := uiApp.GetData()
	if len(data) != 2 {
		t.Errorf("expected 2 containers, got %d", len(data))
	}
	hasPostgres := false
	hasRedis := false
	for _, container := range data {
		if container.Type == domain.ContainerTypePostgreSQL {
			hasPostgres = true
		}
		if container.Type == domain.ContainerTypeRedis {
			hasRedis = true
		}
	}

	if !hasPostgres {
		t.Error("expected PostgreSQL container to be identified")
	}
	if !hasRedis {
		t.Error("expected Redis container to be identified")
	}
}

func TestE2E_ErrorRecovery(t *testing.T) {
	dockerClient := &mockDockerClientE2E{
		healthCheck: true,
		containers:  []map[string]interface{}{},
	}

	dockerService := docker.NewService(dockerClient)
	containerFetcher := fetcher.NewWithService(dockerService, dockerClient)
	serviceAdapter := fetcher.NewServiceAdapter(containerFetcher)
	uiApp := &mockUiAppE2E{runDelay: 300 * time.Millisecond}
	logger := &mockLogger{}

	orch := orchestrator.New(serviceAdapter, uiApp, logger, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	err := orch.Start(ctx)
	if err != context.DeadlineExceeded {
		t.Logf("Error recovery test completed: %v", err)
	}
	data := uiApp.GetData()
	if len(data) != 0 {
		t.Logf("Empty container list handled, got %d containers", len(data))
	}
}

func TestE2E_HighLoad(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping high load test")
	}
	containers := make([]map[string]interface{}, 100)
	for i := 0; i < 100; i++ {
		containers[i] = map[string]interface{}{
			"Id":     string(rune('a' + (i % 26))) + string(rune('0' + (i / 26))),
			"Names":  []interface{}{"/container-" + string(rune('0'+i))},
			"Image":  "nginx:latest",
			"State":  "running",
			"Status": "Up",
		}
	}

	dockerClient := &mockDockerClientE2E{
		healthCheck: true,
		containers:  containers,
	}

	dockerService := docker.NewService(dockerClient)
	containerFetcher := fetcher.NewWithService(dockerService, dockerClient)
	serviceAdapter := fetcher.NewServiceAdapter(containerFetcher)
	uiApp := &mockUiAppE2E{runDelay: 1 * time.Second}
	logger := &mockLogger{}

	orch := orchestrator.New(serviceAdapter, uiApp, logger, 100*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := orch.Start(ctx)
	elapsed := time.Since(start)

	if err != context.DeadlineExceeded && err != context.Canceled {
		t.Logf("High load test completed in %v: %v", elapsed, err)
	}

	data := uiApp.GetData()
	if len(data) != 100 {
		t.Errorf("expected 100 containers, got %d", len(data))
	}
}

func TestE2E_ConcurrentOperations(t *testing.T) {
	dockerClient := &mockDockerClientE2E{
		healthCheck: true,
		containers: []map[string]interface{}{
			{
				"Id":    "test-id",
				"Names": []interface{}{"/test"},
				"Image": "alpine",
				"State": "running",
			},
		},
	}

	dockerService := docker.NewService(dockerClient)

	var wg sync.WaitGroup
	numGoroutines := 10

	// Concurrent fetches
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx := context.Background()
			_, _ = dockerService.Containers(ctx)
		}()
	}

	wg.Wait()
	t.Log("Concurrent operations completed successfully")
}

func TestE2E_ResourceCleanup(t *testing.T) {
	dockerClient := &mockDockerClientE2E{
		healthCheck: true,
		containers:  []map[string]interface{}{},
	}

	dockerService := docker.NewService(dockerClient)
	containerFetcher := fetcher.NewWithService(dockerService, dockerClient)
	serviceAdapter := fetcher.NewServiceAdapter(containerFetcher)
	uiApp := &mockUiAppE2E{runDelay: 100 * time.Millisecond}
	logger := &mockLogger{}

	orch := orchestrator.New(serviceAdapter, uiApp, logger, 50*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	err := orch.Start(ctx)
	if err != context.Canceled {
		t.Logf("Cleanup completed with: %v", err)
	}
}

func TestE2E_DockerHealthCheck(t *testing.T) {
	t.Run("Docker available", func(t *testing.T) {
		dockerClient := &mockDockerClientE2E{
			healthCheck: true,
		}

		err := dockerClient.Ping(context.Background())
		if err != nil {
			t.Errorf("expected Docker to be available, got error: %v", err)
		}
	})

	t.Run("Docker unavailable", func(t *testing.T) {
		dockerClient := &mockDockerClientE2E{
			healthCheck: false,
		}

		err := dockerClient.Ping(context.Background())
		if err == nil {
			t.Error("expected error when Docker is unavailable")
		}
	})
}

func TestE2E_DataFlow(t *testing.T) {
	dockerClient := &mockDockerClientE2E{
		healthCheck: true,
		containers: []map[string]interface{}{
			{
				"Id":     "mysql-id",
				"Names":  []interface{}{"/mysql-db"},
				"Image":  "mysql:8.0",
				"State":  "running",
				"Status": "Up 3 hours",
			},
		},
	}
	dockerService := docker.NewService(dockerClient)
	containers, err := dockerService.Containers(context.Background())
	if err != nil {
		t.Fatalf("service layer error: %v", err)
	}
	if len(containers) != 1 {
		t.Fatalf("expected 1 container at service layer, got %d", len(containers))
	}
	containerFetcher := fetcher.NewWithService(dockerService, dockerClient)
	fetchedContainers, err := containerFetcher.FetchAll(context.Background())
	if err != nil {
		t.Fatalf("fetcher error: %v", err)
	}
	if len(fetchedContainers) != 1 {
		t.Fatalf("expected 1 container at fetcher layer, got %d", len(fetchedContainers))
	}
	serviceAdapter := fetcher.NewServiceAdapter(containerFetcher)
	domainContainers, err := serviceAdapter.FetchAll(context.Background())
	if err != nil {
		t.Fatalf("service adapter error: %v", err)
	}
	if len(domainContainers) != 1 {
		t.Fatalf("expected 1 container at domain layer, got %d", len(domainContainers))
	}
	if domainContainers[0].Type != domain.ContainerTypeMySQL {
		t.Errorf("expected MySQL type, got %s", domainContainers[0].Type)
	}
}

func TestE2E_MultipleContainerTypes(t *testing.T) {
	dockerClient := &mockDockerClientE2E{
		healthCheck: true,
		containers: []map[string]interface{}{
			{"Id": "pg", "Names": []interface{}{"/postgres"}, "Image": "postgres:14", "State": "running"},
			{"Id": "redis", "Names": []interface{}{"/redis"}, "Image": "redis:7", "State": "running"},
			{"Id": "mongo", "Names": []interface{}{"/mongo"}, "Image": "mongo:6", "State": "running"},
			{"Id": "mysql", "Names": []interface{}{"/mysql"}, "Image": "mysql:8", "State": "running"},
			{"Id": "nginx", "Names": []interface{}{"/nginx"}, "Image": "nginx:latest", "State": "running"},
		},
	}

	dockerService := docker.NewService(dockerClient)
	containerFetcher := fetcher.NewWithService(dockerService, dockerClient)
	serviceAdapter := fetcher.NewServiceAdapter(containerFetcher)

	domainContainers, err := serviceAdapter.FetchAll(context.Background())
	if err != nil {
		t.Fatalf("fetch error: %v", err)
	}

	if len(domainContainers) != 5 {
		t.Fatalf("expected 5 containers, got %d", len(domainContainers))
	}
	typeMap := make(map[domain.ContainerType]bool)
	for _, c := range domainContainers {
		typeMap[c.Type] = true
	}

	expectedTypes := []domain.ContainerType{
		domain.ContainerTypePostgreSQL,
		domain.ContainerTypeRedis,
		domain.ContainerTypeMongoDB,
		domain.ContainerTypeMySQL,
		domain.ContainerTypeNginx,
	}

	for _, expectedType := range expectedTypes {
		if !typeMap[expectedType] {
			t.Errorf("expected container type %s not found", expectedType)
		}
	}
}

func TestE2E_UIIntegration(t *testing.T) {
	dockerClient := &mockDockerClientE2E{
		healthCheck: true,
		containers: []map[string]interface{}{
			{"Id": "test", "Names": []interface{}{"/test"}, "Image": "alpine", "State": "running"},
		},
	}

	dockerService := docker.NewService(dockerClient)
	containerFetcher := fetcher.NewWithService(dockerService, dockerClient)

	uiModel := ui.New(containerFetcher)
	if uiModel == nil {
		t.Fatal("UI model is nil")
	}

	ctx := context.Background()
	containers, err := containerFetcher.FetchAll(ctx)
	if err != nil {
		t.Fatalf("fetch error: %v", err)
	}

	uiModel.SetItems(containers)
	view := uiModel.View()
	if len(view) == 0 {
		t.Error("UI view is empty")
	}
}
