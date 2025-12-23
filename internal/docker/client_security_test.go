package docker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientSecurity_MaliciousContainerID(t *testing.T) {
	testCases := []struct {
		name        string
		containerID string
		expectError bool
	}{
		{"SQL injection attempt", "abc123'; DROP TABLE containers; --", false},
		{"Path traversal attempt", "../../../etc/passwd", false},
		{"Command injection", "abc123 && rm -rf /", false},
		{"URL encoding attack", "%2e%2e%2f%2e%2e%2f", false},
		{"Null byte injection", "abc123\x00malicious", false},
		{"Valid container ID", "abc123", false},
		{"Long container ID", strings.Repeat("a", 1000), false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "/containers/") {
					if strings.Contains(r.URL.Path, "../") {
						t.Error("Path traversal detected in URL")
					}
					w.WriteHeader(http.StatusOK)
					w.Write([]byte(`{}`))
				} else {
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()

			client, err := NewClientWithOptions(WithBaseURL(server.URL), WithTimeout(1*time.Second))
			if err != nil {
				t.Fatalf("failed to create client: %v", err)
			}

			ctx := context.Background()
			err = client.ContainerInspect(ctx, tc.containerID, &struct{}{})
			if tc.expectError && err == nil {
				t.Error("expected error but got none")
			}
			if !tc.expectError && err != nil && !strings.Contains(err.Error(), "404") {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestClientSecurity_TimeoutAttack(t *testing.T) {
	slowServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Second) // Simulate slow response
		w.WriteHeader(http.StatusOK)
	}))
	defer slowServer.Close()

	client, err := NewClientWithOptions(WithBaseURL(slowServer.URL), WithTimeout(100*time.Millisecond))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	ctx := context.Background()
	err = client.Ping(ctx)
	if err == nil {
		t.Error("expected timeout error but got none")
	}
}

func TestClientSecurity_ContextCancellation(t *testing.T) {
	blockingServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(10 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer blockingServer.Close()

	client, err := NewClientWithOptions(WithBaseURL(blockingServer.URL), WithTimeout(10*time.Second))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err = client.Ping(ctx)
	if err == nil {
		t.Error("expected context cancellation error")
	}
	if !errors.Is(err, context.DeadlineExceeded) && !strings.Contains(err.Error(), "context") {
		t.Errorf("expected context error, got: %v", err)
	}
}

func TestClientSecurity_LargeResponse(t *testing.T) {
	hugeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/json") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`[`))
			for i := 0; i < 10000; i++ {
				fmt.Fprintf(w, `{"Id":"id%d","Names":["/container%d"],"Image":"test","State":"running"},`, i, i)
			}
			w.Write([]byte(`{"Id":"last","Names":["/last"],"Image":"test","State":"running"}]`))
		} else {
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer hugeServer.Close()

	client, err := NewClientWithOptions(WithBaseURL(hugeServer.URL), WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	ctx := context.Background()
	containers, err := client.ListContainers(ctx)
	if err != nil {
		t.Fatalf("failed to list containers: %v", err)
	}
	if len(containers) != 10001 {
		t.Errorf("expected 10001 containers, got %d", len(containers))
	}
}

func TestClientSecurity_MalformedJSON(t *testing.T) {
	testCases := []struct {
		name     string
		response string
	}{
		{"Incomplete JSON", `{"Id":"abc","Names":["/test"`},
		{"Invalid characters", `{"Id":"\x00\x01\x02"}`},
		{"Deeply nested JSON", strings.Repeat(`{"a":`, 10000) + `1` + strings.Repeat(`}`, 10000)},
		{"Non-JSON response", `This is not JSON at all`},
		{"Empty response", ``},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(tc.response))
			}))
			defer server.Close()

			client, err := NewClientWithOptions(WithBaseURL(server.URL), WithTimeout(1*time.Second))
			if err != nil {
				t.Fatalf("failed to create client: %v", err)
			}

			ctx := context.Background()
			_, err = client.ListContainers(ctx)
			if err == nil {
				t.Error("expected error for malformed JSON")
			}
		})
	}
}

func TestClientSecurity_HTTPStatusCodes(t *testing.T) {
	testCases := []struct {
		statusCode int
		expectHTTPError bool
	}{
		{http.StatusOK, false},
		{http.StatusBadRequest, true},
		{http.StatusUnauthorized, true},
		{http.StatusForbidden, true},
		{http.StatusNotFound, true},
		{http.StatusInternalServerError, true},
		{http.StatusBadGateway, true},
		{http.StatusServiceUnavailable, true},
	}

	for _, tc := range testCases {
		t.Run(fmt.Sprintf("Status_%d", tc.statusCode), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.statusCode)
				if tc.statusCode >= 400 {
					w.Write([]byte(`{"message":"error occurred"}`))
				} else {
					w.Write([]byte(`[]`))
				}
			}))
			defer server.Close()

			client, err := NewClientWithOptions(WithBaseURL(server.URL), WithTimeout(1*time.Second))
			if err != nil {
				t.Fatalf("failed to create client: %v", err)
			}

			ctx := context.Background()
			_, err = client.ListContainers(ctx)
			
			if tc.expectHTTPError {
				if err == nil {
					t.Error("expected HTTP error but got none")
				}
				var httpErr *HTTPError
				if !errors.As(err, &httpErr) {
					t.Errorf("expected HTTPError type, got: %T", err)
				} else if httpErr.Status != tc.statusCode {
					t.Errorf("expected status %d, got %d", tc.statusCode, httpErr.Status)
				}
			} else if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestClientSecurity_ConcurrentRequests(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`[]`))
	}))
	defer server.Close()

	client, err := NewClientWithOptions(WithBaseURL(server.URL), WithTimeout(1*time.Second))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	const numGoroutines = 100
	done := make(chan bool, numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func() {
			ctx := context.Background()
			_, _ = client.ListContainers(ctx)
			done <- true
		}()
	}

	for i := 0; i < numGoroutines; i++ {
		<-done
	}

	if callCount != numGoroutines {
		t.Errorf("expected %d calls, got %d", numGoroutines, callCount)
	}
}

func TestClientSecurity_HeaderInjection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for key, values := range r.Header {
			for _, value := range values {
				if strings.Contains(value, "\n") || strings.Contains(value, "\r") {
					t.Errorf("Header injection detected: %s = %s", key, value)
				}
			}
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`OK`))
	}))
	defer server.Close()

	client, err := NewClientWithOptions(WithBaseURL(server.URL), WithTimeout(1*time.Second))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	ctx := context.Background()
	err = client.Ping(ctx)
	if err != nil {
		t.Errorf("ping failed: %v", err)
	}
}

func TestClientSecurity_RedirectAttack(t *testing.T) {
	redirectCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if redirectCount < 5 {
			redirectCount++
			w.Header().Set("Location", server.URL+"/_ping")
			w.WriteHeader(http.StatusFound)
		} else {
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	client, err := NewClientWithOptions(WithBaseURL(server.URL), WithTimeout(1*time.Second))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	ctx := context.Background()
	err = client.Ping(ctx)
	if err != nil && !strings.Contains(err.Error(), "redirect") {
		t.Logf("Redirect handling: %v", err)
	}
}

func TestClientSecurity_ResourceExhaustion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		for i := 0; i < 1000000; i++ {
			fmt.Fprintf(w, `{"chunk":%d}`, i)
			if i%1000 == 0 {
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			}
		}
	}))
	defer server.Close()

	client, err := NewClientWithOptions(WithBaseURL(server.URL), WithTimeout(100*time.Millisecond))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	ctx := context.Background()
	_, err = client.ListContainers(ctx)
	if err == nil {
		t.Error("expected timeout error for resource exhaustion")
	}
}

func TestClientOptions(t *testing.T) {
	t.Run("Custom timeout", func(t *testing.T) {
		client, err := NewClientWithOptions(WithTimeout(10 * time.Second))
		if err != nil {
			t.Fatalf("failed to create client: %v", err)
		}
		if client == nil {
			t.Error("client is nil")
		}
	})

	t.Run("Custom base URL", func(t *testing.T) {
		client, err := NewClientWithOptions(WithBaseURL("http://custom-docker:2375"))
		if err != nil {
			t.Fatalf("failed to create client: %v", err)
		}
		impl := client.(*dockerClientImpl)
		if impl.url != "http://custom-docker:2375" {
			t.Errorf("expected custom URL, got %s", impl.url)
		}
	})

	t.Run("Multiple options", func(t *testing.T) {
		client, err := NewClientWithOptions(
			WithTimeout(5*time.Second),
			WithBaseURL("http://test:1234"),
		)
		if err != nil {
			t.Fatalf("failed to create client: %v", err)
		}
		impl := client.(*dockerClientImpl)
		if impl.url != "http://test:1234" {
			t.Errorf("expected test URL, got %s", impl.url)
		}
	})
}

func TestHTTPError(t *testing.T) {
	err := &HTTPError{
		Op:     "test",
		Status: 404,
		Body:   "not found",
	}

	expectedMsg := "docker test failed: status=404 body=not found"
	if err.Error() != expectedMsg {
		t.Errorf("expected error message %q, got %q", expectedMsg, err.Error())
	}
}

func TestClientGetters(t *testing.T) {
	client, err := NewClientWithOptions(WithBaseURL("http://test"))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	if client.GetUrl() != "http://test" {
		t.Errorf("expected URL 'http://test', got %s", client.GetUrl())
	}

	if client.GetHttpClient() == nil {
		t.Error("expected non-nil HTTP client")
	}
}

func TestClientSecurity_EmptyResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client, err := NewClientWithOptions(WithBaseURL(server.URL), WithTimeout(1*time.Second))
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	ctx := context.Background()
	_, err = client.ListContainers(ctx)
	if err != nil && err != io.EOF {
		t.Logf("Empty response handled: %v", err)
	}
}
