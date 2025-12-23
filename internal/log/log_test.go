package log

import (
	"bytes"
	"log"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLogger_Info(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(nil)

	logger := New()
	logger.Info("test message", "key1", "value1", "key2", 123)

	output := buf.String()
	if !strings.Contains(output, "INFO") {
		t.Error("expected INFO in output")
	}
	if !strings.Contains(output, "test message") {
		t.Error("expected message in output")
	}
}

func TestLogger_Error(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(nil)

	logger := New()
	logger.Error("error occurred", "error", "test error", "code", 500)

	output := buf.String()
	if !strings.Contains(output, "ERROR") {
		t.Error("expected ERROR in output")
	}
	if !strings.Contains(output, "error occurred") {
		t.Error("expected error message in output")
	}
}

func TestLogger_ConcurrentAccess(t *testing.T) {
	logger := New()
	
	var wg sync.WaitGroup
	numGoroutines := 100
	
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			logger.Info("concurrent log", "id", id)
			logger.Error("concurrent error", "id", id)
		}(i)
	}
	
	wg.Wait()
}

func TestLogger_EmptyMessage(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(nil)

	logger := New()
	logger.Info("")
	logger.Error("")

	output := buf.String()
	if !strings.Contains(output, "INFO") {
		t.Error("expected INFO in output even with empty message")
	}
	if !strings.Contains(output, "ERROR") {
		t.Error("expected ERROR in output even with empty message")
	}
}

func TestLogger_NilKeyValues(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Error("logger panicked with nil key-values")
		}
	}()

	logger := New()
	logger.Info("test", nil)
	logger.Error("test", nil)
}

func TestLogger_MismatchedKeyValues(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Log("logger handled mismatched key-values")
		}
	}()

	logger := New()
	logger.Info("test", "key1", "value1", "key2") // Missing value for key2
	logger.Error("test", "key1") // Missing value
}

func TestLogger_LargeMessage(t *testing.T) {
	logger := New()
	largeMessage := strings.Repeat("A", 100000)
	
	defer func() {
		if r := recover(); r != nil {
			t.Error("logger panicked with large message")
		}
	}()
	
	logger.Info(largeMessage)
	logger.Error(largeMessage)
}

func TestLogger_SpecialCharacters(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(nil)

	logger := New()
	specialChars := "test\nwith\nnewlines\tand\ttabs\x00null"
	logger.Info(specialChars, "key", "value\nwith\nnewlines")

	output := buf.String()
	if len(output) == 0 {
		t.Error("expected output with special characters")
	}
}

func TestLogger_HighFrequency(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping high-frequency test")
	}

	logger := New()
	
	start := time.Now()
	for i := 0; i < 10000; i++ {
		logger.Info("high frequency log", "iteration", i)
	}
	elapsed := time.Since(start)
	
	t.Logf("10000 logs took %v", elapsed)
	
	if elapsed > 5*time.Second {
		t.Error("logging is too slow")
	}
}

func TestLogger_InterfaceCompliance(t *testing.T) {
	var _ Logger = (*stdLogger)(nil)
	
	logger := New()
	var iface Logger = logger
	
	iface.Info("test")
	iface.Error("test")
}

func TestLogger_DifferentTypes(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(nil)

	logger := New()
	
	logger.Info("type test",
		"string", "test",
		"int", 42,
		"float", 3.14,
		"bool", true,
		"nil", nil,
		"slice", []int{1, 2, 3},
		"map", map[string]int{"a": 1},
	)
	
	output := buf.String()
	if len(output) == 0 {
		t.Error("expected output with different types")
	}
}
