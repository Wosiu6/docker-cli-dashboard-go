package benchmark

import (
	"context"
	"testing"
	"time"

	"github.com/wosiu6/docky-go/internal/model"
)

func BenchmarkParseEnv(b *testing.B) {
	env := []string{
		"KEY1=value1",
		"KEY2=value2",
		"KEY3=value3",
		"KEY4=value4",
		"KEY5=value5",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = model.ParseEnv(env)
	}
}

func BenchmarkParseEnv_Large(b *testing.B) {
	env := make([]string, 100)
	for i := 0; i < 100; i++ {
		env[i] = "KEY" + string(rune('0'+i%10)) + "=value" + string(rune('0'+i%10))
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = model.ParseEnv(env)
	}
}

func BenchmarkParseEnv_Empty(b *testing.B) {
	env := []string{}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = model.ParseEnv(env)
	}
}

func BenchmarkParseEnv_LongValues(b *testing.B) {
	env := []string{
		"KEY1=" + string(make([]byte, 1000)),
		"KEY2=" + string(make([]byte, 1000)),
		"KEY3=" + string(make([]byte, 1000)),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = model.ParseEnv(env)
	}
}

func BenchmarkContextWithTimeout(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		cancel()
		_ = ctx
	}
}

func BenchmarkContextWithCancel(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_ = ctx
	}
}

func BenchmarkStringContains(b *testing.B) {
	tests := []struct {
		name   string
		str    string
		substr string
	}{
		{"Short string", "postgres:14", "postgres"},
		{"Long string", string(make([]byte, 1000)), "pattern"},
		{"Not found", "abcdefghijklmnop", "xyz"},
	}

	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = contains(tt.str, tt.substr)
			}
		})
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 || s[0] == substr[0])
}

func BenchmarkMapAccess(b *testing.B) {
	m := make(map[string]string, 100)
	for i := 0; i < 100; i++ {
		m["key"+string(rune('0'+i%10))] = "value" + string(rune('0'+i%10))
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = m["key5"]
	}
}

func BenchmarkSliceAppend(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		slice := make([]string, 0, 100)
		for j := 0; j < 100; j++ {
			slice = append(slice, "value")
		}
	}
}

func BenchmarkSlicePrealloc(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		slice := make([]string, 100)
		for j := 0; j < 100; j++ {
			slice[j] = "value"
		}
	}
}

func BenchmarkConcurrentMapAccess(b *testing.B) {
	m := make(map[string]string)
	m["key"] = "value"

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, _ = m["key"]
		}
	})
}

func BenchmarkMemoryAllocation(b *testing.B) {
	b.Run("Small allocation", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = make([]byte, 64)
		}
	})

	b.Run("Large allocation", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = make([]byte, 64*1024)
		}
	})

	b.Run("Huge allocation", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = make([]byte, 1024*1024)
		}
	})
}
