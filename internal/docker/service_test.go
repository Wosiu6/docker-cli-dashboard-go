package docker

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

type mockDockerClientService struct {
	pingErr       error
	listErr       error
	statsErr      error
	inspectErr    error
	containers    []map[string]interface{}
	pingCalls     int
	listCalls     int
	statsCalls    int
	inspectCalls  int
}

func (m *mockDockerClientService) Ping(ctx context.Context) error {
	m.pingCalls++
	return m.pingErr
}

func (m *mockDockerClientService) ListContainers(ctx context.Context) ([]map[string]interface{}, error) {
	m.listCalls++
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.containers, nil
}

func (m *mockDockerClientService) ContainerStats(ctx context.Context, id string, dest interface{}) error {
	m.statsCalls++
	return m.statsErr
}

func (m *mockDockerClientService) ContainerInspect(ctx context.Context, id string, dest interface{}) error {
	m.inspectCalls++
	return m.inspectErr
}

func (m *mockDockerClientService) GetHttpClient() *http.Client {
	return &http.Client{}
}

func (m *mockDockerClientService) GetUrl() string {
	return "http://mock"
}

func TestService_Health(t *testing.T) {
	t.Run("Success", func(t *testing.T) {
		mock := &mockDockerClientService{}
		svc := NewService(mock)
		
		err := svc.Health(context.Background())
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
		if mock.pingCalls != 1 {
			t.Errorf("expected 1 ping call, got %d", mock.pingCalls)
		}
	})

	t.Run("Ping error", func(t *testing.T) {
		expectedErr := errors.New("connection refused")
		mock := &mockDockerClientService{pingErr: expectedErr}
		svc := NewService(mock)
		
		err := svc.Health(context.Background())
		if err != expectedErr {
			t.Errorf("expected error %v, got %v", expectedErr, err)
		}
	})

	t.Run("Context cancellation", func(t *testing.T) {
		mock := &mockDockerClientService{}
		svc := NewService(mock)
		
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // Cancel immediately
		
		err := svc.Health(ctx)
		if err != nil && err != context.Canceled {
			t.Logf("Context cancellation handled: %v", err)
		}
	})
}

func TestService_Containers(t *testing.T) {
	t.Run("Success with empty list", func(t *testing.T) {
		mock := &mockDockerClientService{containers: []map[string]interface{}{}}
		svc := NewService(mock)
		
		containers, err := svc.Containers(context.Background())
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
		if len(containers) != 0 {
			t.Errorf("expected 0 containers, got %d", len(containers))
		}
		if mock.listCalls != 1 {
			t.Errorf("expected 1 list call, got %d", mock.listCalls)
		}
	})

	t.Run("Success with containers", func(t *testing.T) {
		testContainers := []map[string]interface{}{
			{"Id": "abc123", "Names": []string{"/test1"}, "State": "running"},
			{"Id": "def456", "Names": []string{"/test2"}, "State": "stopped"},
		}
		mock := &mockDockerClientService{containers: testContainers}
		svc := NewService(mock)
		
		containers, err := svc.Containers(context.Background())
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
		if len(containers) != 2 {
			t.Errorf("expected 2 containers, got %d", len(containers))
		}
	})

	t.Run("List error", func(t *testing.T) {
		expectedErr := errors.New("docker daemon not responding")
		mock := &mockDockerClientService{listErr: expectedErr}
		svc := NewService(mock)
		
		_, err := svc.Containers(context.Background())
		if err != expectedErr {
			t.Errorf("expected error %v, got %v", expectedErr, err)
		}
	})

	t.Run("Context timeout", func(t *testing.T) {
		mock := &mockDockerClientService{containers: []map[string]interface{}{}}
		svc := NewService(mock)
		
		ctx, cancel := context.WithTimeout(context.Background(), 0)
		defer cancel()
		
		_, err := svc.Containers(ctx)
		if err != nil {
			t.Logf("Context timeout handled: %v", err)
		}
	})
}

func TestService_Stats(t *testing.T) {
	t.Run("Success", func(t *testing.T) {
		mock := &mockDockerClientService{}
		svc := NewService(mock)
		
		var stats struct{}
		err := svc.Stats(context.Background(), "container123", &stats)
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
		if mock.statsCalls != 1 {
			t.Errorf("expected 1 stats call, got %d", mock.statsCalls)
		}
	})

	t.Run("Stats error", func(t *testing.T) {
		expectedErr := errors.New("container not found")
		mock := &mockDockerClientService{statsErr: expectedErr}
		svc := NewService(mock)
		
		var stats struct{}
		err := svc.Stats(context.Background(), "nonexistent", &stats)
		if err != expectedErr {
			t.Errorf("expected error %v, got %v", expectedErr, err)
		}
	})

	t.Run("Nil destination", func(t *testing.T) {
		mock := &mockDockerClientService{}
		svc := NewService(mock)
		
		err := svc.Stats(context.Background(), "container123", nil)
		if err != nil {
			t.Logf("Nil destination handled: %v", err)
		}
	})

	t.Run("Multiple stats calls", func(t *testing.T) {
		mock := &mockDockerClientService{}
		svc := NewService(mock)
		
		for i := 0; i < 5; i++ {
			var stats struct{}
			_ = svc.Stats(context.Background(), "container123", &stats)
		}
		
		if mock.statsCalls != 5 {
			t.Errorf("expected 5 stats calls, got %d", mock.statsCalls)
		}
	})
}

func TestService_Inspect(t *testing.T) {
	t.Run("Success", func(t *testing.T) {
		mock := &mockDockerClientService{}
		svc := NewService(mock)
		
		var inspect struct{}
		err := svc.Inspect(context.Background(), "container123", &inspect)
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
		if mock.inspectCalls != 1 {
			t.Errorf("expected 1 inspect call, got %d", mock.inspectCalls)
		}
	})

	t.Run("Inspect error", func(t *testing.T) {
		expectedErr := errors.New("permission denied")
		mock := &mockDockerClientService{inspectErr: expectedErr}
		svc := NewService(mock)
		
		var inspect struct{}
		err := svc.Inspect(context.Background(), "restricted", &inspect)
		if err != expectedErr {
			t.Errorf("expected error %v, got %v", expectedErr, err)
		}
	})

	t.Run("Empty container ID", func(t *testing.T) {
		mock := &mockDockerClientService{}
		svc := NewService(mock)
		
		var inspect struct{}
		err := svc.Inspect(context.Background(), "", &inspect)
		if mock.inspectCalls != 1 {
			t.Errorf("expected 1 inspect call even with empty ID, got %d", mock.inspectCalls)
		}
		// Error handling depends on implementation
		if err != nil {
			t.Logf("Empty ID handled: %v", err)
		}
	})
}

func TestService_ConcurrentAccess(t *testing.T) {
	mock := &mockDockerClientService{
		containers: []map[string]interface{}{
			{"Id": "abc", "Names": []string{"/test"}},
		},
	}
	svc := NewService(mock)
	
	const numGoroutines = 50
	done := make(chan bool, numGoroutines)
	
	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			ctx := context.Background()
			switch id % 4 {
			case 0:
				_ = svc.Health(ctx)
			case 1:
				_, _ = svc.Containers(ctx)
			case 2:
				var stats struct{}
				_ = svc.Stats(ctx, "test", &stats)
			case 3:
				var inspect struct{}
				_ = svc.Inspect(ctx, "test", &inspect)
			}
			done <- true
		}(i)
	}
	
	for i := 0; i < numGoroutines; i++ {
		<-done
	}
	
	totalCalls := mock.pingCalls + mock.listCalls + mock.statsCalls + mock.inspectCalls
	if totalCalls != numGoroutines {
		t.Errorf("expected %d total calls, got %d", numGoroutines, totalCalls)
	}
}

func TestService_NilClient(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("expected panic with nil client")
		}
	}()
	
	svc := NewService(nil)
	_ = svc.Health(context.Background())
}

func TestService_InterfaceCompliance(t *testing.T) {
	var _ Service = (*serviceImpl)(nil)
	
	mock := &mockDockerClientService{}
	svc := NewService(mock)
	var iface Service = svc
	ctx := context.Background()
	
	_ = iface.Health(ctx)
	_, _ = iface.Containers(ctx)
	_ = iface.Stats(ctx, "test", &struct{}{})
	_ = iface.Inspect(ctx, "test", &struct{}{})
}

func TestService_ErrorPropagation(t *testing.T) {
	testErr := errors.New("custom error")
	
	tests := []struct {
		name     string
		setupFn  func(*mockDockerClientService)
		testFn   func(Service) error
	}{
		{
			name:    "Health error propagation",
			setupFn: func(m *mockDockerClientService) { m.pingErr = testErr },
			testFn:  func(s Service) error { return s.Health(context.Background()) },
		},
		{
			name:    "Containers error propagation",
			setupFn: func(m *mockDockerClientService) { m.listErr = testErr },
			testFn:  func(s Service) error { _, err := s.Containers(context.Background()); return err },
		},
		{
			name:    "Stats error propagation",
			setupFn: func(m *mockDockerClientService) { m.statsErr = testErr },
			testFn:  func(s Service) error { return s.Stats(context.Background(), "test", &struct{}{}) },
		},
		{
			name:    "Inspect error propagation",
			setupFn: func(m *mockDockerClientService) { m.inspectErr = testErr },
			testFn:  func(s Service) error { return s.Inspect(context.Background(), "test", &struct{}{}) },
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockDockerClientService{}
			tt.setupFn(mock)
			svc := NewService(mock)
			
			err := tt.testFn(svc)
			if err != testErr {
				t.Errorf("expected error %v, got %v", testErr, err)
			}
		})
	}
}
