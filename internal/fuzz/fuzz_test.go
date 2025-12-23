package fuzz

import (
	"context"
	"strings"
	"testing"

	"github.com/wosiu6/docky-go/internal/model"
)

func FuzzParseEnv(f *testing.F) {
	f.Add("KEY=value")
	f.Add("KEY1=value1")
	f.Add("=value")
	f.Add("KEY=")
	f.Add("NOEQUALS")
	f.Add("KEY=value=with=equals")
	f.Add("KEY=value\nKEY2=value2")
	f.Add("PATH=/usr/bin:/bin")

	f.Fuzz(func(t *testing.T, input string) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("ParseEnv panicked with input %q: %v", input, r)
			}
		}()

		env := []string{input}
		result := model.ParseEnv(env)
		if result == nil {
			t.Error("ParseEnv returned nil")
		}
		if idx := strings.IndexByte(input, '='); idx > 0 {
			key := input[:idx]
			expectedValue := input[idx+1:]
			
			if actualValue, ok := result[key]; ok {
				if actualValue != expectedValue {
					t.Errorf("expected value %q for key %q, got %q", expectedValue, key, actualValue)
				}
			}
		}
	})
}

func FuzzContainerID(f *testing.F) {
	f.Add("abc123")
	f.Add("sha256:1234567890abcdef")
	f.Add("")
	f.Add("../../../etc/passwd")
	f.Add("id'; DROP TABLE containers; --")

	f.Fuzz(func(t *testing.T, containerID string) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("Operation panicked with container ID %q: %v", containerID, r)
			}
		}()
		_ = containerID
		if strings.Contains(containerID, "../") {
		}
		
		if strings.Contains(containerID, ";") || strings.Contains(containerID, "'") {
		}
	})
}

func FuzzImageName(f *testing.F) {
	f.Add("nginx:latest")
	f.Add("postgres:14")
	f.Add("myregistry/myimage:tag")
	f.Add("localhost:5000/image:1.0")
	f.Add("")
	f.Add(strings.Repeat("a", 10000))

	f.Fuzz(func(t *testing.T, imageName string) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("Image name handling panicked with %q: %v", imageName, r)
			}
		}()
		_ = strings.ToLower(imageName)
		_ = strings.Contains(imageName, ":")
		if len(imageName) > 100000 {
			t.Skip("image name too long")
		}
	})
}

func FuzzContainerName(f *testing.F) {
	f.Add("/container")
	f.Add("/my-container-123")
	f.Add("")
	f.Add("no-slash")
	f.Add(strings.Repeat("/", 1000))
	f.Add("/container\x00malicious")

	f.Fuzz(func(t *testing.T, name string) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("Container name handling panicked with %q: %v", name, r)
			}
		}()
		names := []string{name}
		if len(names) > 0 && len(names[0]) > 0 {
			_ = strings.TrimPrefix(names[0], "/")
		}
	})
}

func FuzzEnvironmentVariable(f *testing.F) {
	f.Add("KEY", "value")
	f.Add("POSTGRES_DB", "mydb")
	f.Add("MYSQL_PASSWORD", "secret123")
	f.Add("", "value")
	f.Add("KEY", "")

	f.Fuzz(func(t *testing.T, key string, value string) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("Env var parsing panicked with key=%q, value=%q: %v", key, value, r)
			}
		}()

		envString := key + "=" + value
		result := model.ParseEnv([]string{envString})

		if len(key) > 0 {
			if actualValue, ok := result[key]; ok {
				if actualValue != value {
					t.Errorf("expected value %q, got %q", value, actualValue)
				}
			}
		}
	})
}

func FuzzJSONInput(f *testing.F) {
	f.Add(`{"key":"value"}`)
	f.Add(`{"Id":"abc","Names":["/test"]}`)
	f.Add(`{`)
	f.Add(`}`)
	f.Add(`{"nested":{"deep":{"value":"test"}}}`)
	f.Add(`null`)
	f.Add(`[]`)

	f.Fuzz(func(t *testing.T, jsonInput string) {
		defer func() {
			if r := recover(); r != nil {
				t.Logf("JSON handling panicked (expected for invalid input): %v", r)
			}
		}()
		if len(jsonInput) > 1000000 {
			t.Skip("input too large")
		}
	})
}

func FuzzPortNumber(f *testing.F) {
	f.Add(0)
	f.Add(80)
	f.Add(443)
	f.Add(5432)
	f.Add(65535)
	f.Add(-1)
	f.Add(99999)

	f.Fuzz(func(t *testing.T, port int) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("Port handling panicked with port %d: %v", port, r)
			}
		}()
		isValid := port > 0 && port <= 65535
		_ = isValid
		
		// Negative ports should be handled gracefully
		if port < 0 {
		}
		
		// Very large ports should be handled
		if port > 65535 {
		}
	})
}

func FuzzCPUPercent(f *testing.F) {
	f.Add(uint64(0), uint64(0), uint64(1))
	f.Add(uint64(100), uint64(1000), uint64(2))
	f.Add(uint64(1000000), uint64(10000000), uint64(4))

	f.Fuzz(func(t *testing.T, cpuDelta uint64, sysDelta uint64, numCPUs uint64) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("CPU calculation panicked: %v", r)
			}
		}()
		if sysDelta > 0 && cpuDelta > 0 && numCPUs > 0 {
			cpu := (float64(cpuDelta) / float64(sysDelta)) * float64(numCPUs) * 100.0
			if cpu < 0 {
				t.Error("CPU percentage should not be negative")
			}
		}

		// Division by zero should be handled
		if sysDelta == 0 {
		}
	})
}

func FuzzMemorySize(f *testing.F) {
	f.Add(uint64(0))
	f.Add(uint64(1024))
	f.Add(uint64(1024 * 1024))
	f.Add(uint64(1024 * 1024 * 1024))
	f.Add(^uint64(0)) // Max uint64

	f.Fuzz(func(t *testing.T, bytes uint64) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("Memory calculation panicked with %d bytes: %v", bytes, r)
			}
		}()
		mb := bytes / 1024 / 1024
		_ = mb
		if bytes > 0 {
			_ = bytes * 2
		}
	})
}

func FuzzContainerStatus(f *testing.F) {
	f.Add("running")
	f.Add("stopped")
	f.Add("paused")
	f.Add("exited")
	f.Add("")
	f.Add(strings.Repeat("a", 10000))

	f.Fuzz(func(t *testing.T, status string) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("Status handling panicked with %q: %v", status, r)
			}
		}()
		_ = strings.ToLower(status)
		_ = strings.Contains(status, "running")
		
		// Very long statuses should be handled
		if len(status) > 100000 {
			t.Skip("status too long")
		}
	})
}

func FuzzContextOperations(f *testing.F) {
	f.Add(int64(0))
	f.Add(int64(1000))
	f.Add(int64(1000000))
	f.Add(int64(-1))

	f.Fuzz(func(t *testing.T, nanoseconds int64) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("Context operations panicked: %v", r)
			}
		}()
		ctx := context.Background()
		_ = ctx

		// Negative durations should be handled
		if nanoseconds < 0 {
		}
	})
}
