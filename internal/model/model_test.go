package model

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseEnv(t *testing.T) {
	testCases := []struct {
		name     string
		input    []string
		expected map[string]string
	}{
		{
			name:     "Empty slice",
			input:    []string{},
			expected: map[string]string{},
		},
		{
			name:     "Single variable",
			input:    []string{"KEY=value"},
			expected: map[string]string{"KEY": "value"},
		},
		{
			name:  "Multiple variables",
			input: []string{"KEY1=value1", "KEY2=value2", "KEY3=value3"},
			expected: map[string]string{
				"KEY1": "value1",
				"KEY2": "value2",
				"KEY3": "value3",
			},
		},
		{
			name:     "Empty value",
			input:    []string{"KEY="},
			expected: map[string]string{"KEY": ""},
		},
		{
			name:     "Value with equals sign",
			input:    []string{"KEY=value=with=equals"},
			expected: map[string]string{"KEY": "value=with=equals"},
		},
		{
			name:     "No equals sign",
			input:    []string{"INVALID"},
			expected: map[string]string{},
		},
		{
			name:     "Equals at start",
			input:    []string{"=value"},
			expected: map[string]string{},
		},
		{
			name:  "Mixed valid and invalid",
			input: []string{"VALID=value", "INVALID", "ALSO_VALID=another"},
			expected: map[string]string{
				"VALID":      "value",
				"ALSO_VALID": "another",
			},
		},
		{
			name:     "Whitespace in value",
			input:    []string{"KEY=value with spaces"},
			expected: map[string]string{"KEY": "value with spaces"},
		},
		{
			name:     "Special characters in value",
			input:    []string{"PATH=/usr/local/bin:/usr/bin"},
			expected: map[string]string{"PATH": "/usr/local/bin:/usr/bin"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := ParseEnv(tc.input)
			
			if len(result) != len(tc.expected) {
				t.Errorf("expected %d entries, got %d", len(tc.expected), len(result))
			}
			
			for key, expectedValue := range tc.expected {
				if actualValue, ok := result[key]; !ok {
					t.Errorf("expected key %q not found", key)
				} else if actualValue != expectedValue {
					t.Errorf("for key %q: expected value %q, got %q", key, expectedValue, actualValue)
				}
			}
			for key := range result {
				if _, ok := tc.expected[key]; !ok {
					t.Errorf("unexpected key %q in result", key)
				}
			}
		})
	}
}

func TestParseEnv_Security(t *testing.T) {
	testCases := []struct {
		name  string
		input []string
	}{
		{
			name:  "SQL injection attempt",
			input: []string{"DB_PASS='; DROP TABLE users; --"},
		},
		{
			name:  "Command injection attempt",
			input: []string{"CMD=value && rm -rf /"},
		},
		{
			name:  "Path traversal attempt",
			input: []string{"PATH=../../../etc/passwd"},
		},
		{
			name:  "Null byte injection",
			input: []string{"KEY=value\x00malicious"},
		},
		{
			name:  "Very long value",
			input: []string{"KEY=" + strings.Repeat("A", 100000)},
		},
		{
			name:  "Unicode characters",
			input: []string{"KEY=值=value", "EMOJI=🔒=secure"},
		},
		{
			name:  "Newlines in value",
			input: []string{"KEY=line1\nline2\nline3"},
		},
		{
			name:  "Control characters",
			input: []string{"KEY=\x01\x02\x03\x04"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("ParseEnv panicked with input %v: %v", tc.input, r)
				}
			}()
			
			result := ParseEnv(tc.input)
			for _, env := range tc.input {
				if eq := strings.IndexByte(env, '='); eq > 0 {
					key := env[:eq]
					expectedValue := env[eq+1:]
					if actualValue, ok := result[key]; ok {
						if actualValue != expectedValue {
							t.Errorf("value was modified: expected %q, got %q", expectedValue, actualValue)
						}
					}
				}
			}
		})
	}
}

func TestParseEnv_Performance(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping performance test")
	}
	input := make([]string, 10000)
	for i := 0; i < 10000; i++ {
		input[i] = "KEY" + string(rune('0'+i%10)) + "=value" + string(rune('0'+i%10))
	}

	start := time.Now()
	result := ParseEnv(input)
	elapsed := time.Since(start)

	if len(result) == 0 {
		t.Error("expected non-empty result")
	}

	t.Logf("Parsing 10000 env vars took %v", elapsed)

	if elapsed > 100*time.Millisecond {
		t.Error("parsing is too slow")
	}
}

func TestParseEnv_Duplicates(t *testing.T) {
	input := []string{
		"KEY=value1",
		"KEY=value2",
		"KEY=value3",
	}

	result := ParseEnv(input)

	if len(result) != 1 {
		t.Errorf("expected 1 key, got %d", len(result))
	}
	if result["KEY"] != "value3" {
		t.Errorf("expected last value 'value3', got %q", result["KEY"])
	}
}

func TestParseEnv_EmptyKey(t *testing.T) {
	input := []string{"=value"}
	result := ParseEnv(input)

	if len(result) != 0 {
		t.Errorf("expected empty result with empty key, got %d entries", len(result))
	}
}

func TestParseEnv_ConcurrentAccess(t *testing.T) {
	input := []string{
		"KEY1=value1",
		"KEY2=value2",
		"KEY3=value3",
	}

	var wg sync.WaitGroup
	numGoroutines := 100

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result := ParseEnv(input)
			if len(result) != 3 {
				t.Errorf("expected 3 entries, got %d", len(result))
			}
		}()
	}

	wg.Wait()
}

func TestBaseContainerInfo(t *testing.T) {
	info := BaseContainerInfo{
		ID:         "abc123",
		Names:      []string{"/container1", "/alias1"},
		Image:      "nginx:latest",
		CPUPercent: 12.5,
		Mem:        256,
		Status:     "running",
	}

	if info.ID != "abc123" {
		t.Errorf("expected ID abc123, got %s", info.ID)
	}

	if len(info.Names) != 2 {
		t.Errorf("expected 2 names, got %d", len(info.Names))
	}

	if info.CPUPercent != 12.5 {
		t.Errorf("expected CPU 12.5, got %f", info.CPUPercent)
	}

	if info.Mem != 256 {
		t.Errorf("expected Mem 256, got %d", info.Mem)
	}
}

func TestBaseContainerInfo_EmptyValues(t *testing.T) {
	info := BaseContainerInfo{}

	if info.ID != "" {
		t.Error("expected empty ID")
	}

	if len(info.Names) != 0 {
		t.Error("expected empty Names slice")
	}

	if info.CPUPercent != 0 {
		t.Error("expected zero CPUPercent")
	}

	if info.Mem != 0 {
		t.Error("expected zero Mem")
	}
}

func TestBaseContainerInfo_LargeValues(t *testing.T) {
	info := BaseContainerInfo{
		ID:         strings.Repeat("a", 10000),
		Names:      []string{strings.Repeat("/", 1000) + "name"},
		Image:      strings.Repeat("image", 1000),
		CPUPercent: 999999.99,
		Mem:        ^uint64(0), // Max uint64
		Status:     strings.Repeat("status", 1000),
	}

	if len(info.ID) != 10000 {
		t.Error("ID length was modified")
	}

	if info.Mem != ^uint64(0) {
		t.Error("Mem value was modified")
	}
}
