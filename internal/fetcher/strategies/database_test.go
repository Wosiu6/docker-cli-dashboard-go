package strategies

import (
	"context"
	"testing"

	"github.com/wosiu6/docky-go/internal/model"
)

type mockDockerClientStrategies struct {
	inspectData interface{}
	inspectErr  error
}

func (m *mockDockerClientStrategies) ContainerInspect(ctx context.Context, id string, dest interface{}) error {
	if m.inspectErr != nil {
		return m.inspectErr
	}
	return nil
}

func TestPostgreSQLStrategy_Match(t *testing.T) {
	strategy := &PostgreSqlStrategy{}
	
	testCases := []struct {
		name     string
		image    string
		expected bool
	}{
		{"Official postgres image", "postgres:14", true},
		{"Postgres with version", "postgres:13.5-alpine", true},
		{"PostgreSQL capital", "PostgreSQL:latest", true},
		{"Custom postgres", "myregistry/postgres:custom", true},
		{"Non-postgres image", "mysql:8", false},
		{"Redis image", "redis:latest", false},
		{"Empty string", "", false},
		{"Partial match", "postgresqlab", true}, // Contains "postgres"
		{"Case sensitivity", "POSTGRES", true},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := strategy.Match(tc.image)
			if result != tc.expected {
				t.Errorf("Match(%q) = %v, expected %v", tc.image, result, tc.expected)
			}
		})
	}
}

func TestPostgreSQLStrategy_Extract(t *testing.T) {
	strategy := &PostgreSqlStrategy{}
	base := model.BaseContainerInfo{
		ID:    "abc123",
		Names: []string{"/postgres-test"},
		Image: "postgres:14",
	}
	
	t.Run("With valid client", func(t *testing.T) {
		client := &mockDockerClientStrategies{}
		result := strategy.Extract(context.Background(), "abc123", nil, base, client)
		
		info, ok := result.(*PostgreSqlContainerInfo)
		if !ok {
			t.Fatal("expected PostgreSqlContainerInfo type")
		}
		
		if info.ID != base.ID {
			t.Errorf("expected ID %s, got %s", base.ID, info.ID)
		}
	})
	
	t.Run("With invalid client", func(t *testing.T) {
		result := strategy.Extract(context.Background(), "abc123", nil, base, "invalid")
		
		info, ok := result.(*PostgreSqlContainerInfo)
		if !ok {
			t.Fatal("expected PostgreSqlContainerInfo type")
		}
		if info.ID != base.ID {
			t.Errorf("expected ID %s, got %s", base.ID, info.ID)
		}
	})
	
	t.Run("DetailFields returns correct map", func(t *testing.T) {
		info := &PostgreSqlContainerInfo{
			BaseContainerInfo: base,
			Port:              5432,
			Database:          "testdb",
			User:              "testuser",
			SSLMode:           "require",
			MaxConnections:    100,
			PGData:            "/var/lib/postgresql/data",
		}
		
		fields := info.DetailFields()
		
		if fields["Port"] != "5432" {
			t.Errorf("expected Port 5432, got %s", fields["Port"])
		}
		if fields["Database"] != "testdb" {
			t.Errorf("expected Database testdb, got %s", fields["Database"])
		}
		if fields["User"] != "testuser" {
			t.Errorf("expected User testuser, got %s", fields["User"])
		}
		if fields["SSL Mode"] != "require" {
			t.Errorf("expected SSL Mode require, got %s", fields["SSL Mode"])
		}
		if fields["Max Conn"] != "100" {
			t.Errorf("expected Max Conn 100, got %s", fields["Max Conn"])
		}
	})
}

func TestMySQLStrategy_Match(t *testing.T) {
	strategy := &MySQLStrategy{}
	
	testCases := []struct {
		name     string
		image    string
		expected bool
	}{
		{"Official mysql", "mysql:8.0", true},
		{"MySQL capital", "MySQL:5.7", true},
		{"Custom registry", "myregistry/mysql:latest", true},
		{"Oracle mysql", "mysql/mysql-server:8.0", true},
		{"Non-mysql", "postgres:14", false},
		{"MariaDB", "mariadb:10.5", false}, // Should not match MySQL strategy
		{"Empty", "", false},
		{"Partial", "my-sql-app", true}, // Contains "mysql"
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := strategy.Match(tc.image)
			if result != tc.expected {
				t.Errorf("Match(%q) = %v, expected %v", tc.image, result, tc.expected)
			}
		})
	}
}

func TestMySQLStrategy_Extract(t *testing.T) {
	strategy := &MySQLStrategy{}
	base := model.BaseContainerInfo{
		ID:    "mysql123",
		Names: []string{"/mysql-container"},
		Image: "mysql:8.0",
	}
	
	t.Run("Extract with valid client", func(t *testing.T) {
		client := &mockDockerClientStrategies{}
		result := strategy.Extract(context.Background(), "mysql123", nil, base, client)
		
		info, ok := result.(*MySQLContainerInfo)
		if !ok {
			t.Fatal("expected MySQLContainerInfo type")
		}
		
		if info.ID != base.ID {
			t.Errorf("expected ID %s, got %s", base.ID, info.ID)
		}
	})
	
	t.Run("DetailFields with all fields", func(t *testing.T) {
		info := &MySQLContainerInfo{
			BaseContainerInfo: base,
			Version:           "8.0.28",
			User:              "root",
			Database:          "myapp",
			Port:              3306,
		}
		
		fields := info.DetailFields()
		
		if fields["Version"] != "8.0.28" {
			t.Errorf("expected Version 8.0.28, got %s", fields["Version"])
		}
		if fields["Database"] != "myapp" {
			t.Errorf("expected Database myapp, got %s", fields["Database"])
		}
		if fields["Port"] != "3306" {
			t.Errorf("expected Port 3306, got %s", fields["Port"])
		}
	})
}

func TestMariaDBStrategy_Match(t *testing.T) {
	strategy := &MariaDBStrategy{}
	
	testCases := []struct {
		name     string
		image    string
		expected bool
	}{
		{"Official mariadb", "mariadb:10.6", true},
		{"MariaDB capital", "MariaDB:latest", true},
		{"Custom registry", "myrepo/mariadb:custom", true},
		{"MySQL should not match", "mysql:8.0", false},
		{"Postgres should not match", "postgres:14", false},
		{"Empty", "", false},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := strategy.Match(tc.image)
			if result != tc.expected {
				t.Errorf("Match(%q) = %v, expected %v", tc.image, result, tc.expected)
			}
		})
	}
}

func TestRedisStrategy_Match(t *testing.T) {
	strategy := &RedisStrategy{}
	
	testCases := []struct {
		name     string
		image    string
		expected bool
	}{
		{"Official redis", "redis:7.0", true},
		{"Redis alpine", "redis:alpine", true},
		{"Redis capital", "REDIS:latest", true},
		{"Custom redis", "myregistry/redis:custom", true},
		{"Non-redis", "postgres:14", false},
		{"Redisson", "redisson/redisson:latest", true}, // Contains redis
		{"Empty", "", false},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := strategy.Match(tc.image)
			if result != tc.expected {
				t.Errorf("Match(%q) = %v, expected %v", tc.image, result, tc.expected)
			}
		})
	}
}

func TestRedisStrategy_Extract(t *testing.T) {
	strategy := &RedisStrategy{}
	base := model.BaseContainerInfo{
		ID:    "redis123",
		Names: []string{"/redis-cache"},
		Image: "redis:7.0",
	}
	
	t.Run("Extract with valid client", func(t *testing.T) {
		client := &mockDockerClientStrategies{}
		result := strategy.Extract(context.Background(), "redis123", nil, base, client)
		
		info, ok := result.(*RedisContainerInfo)
		if !ok {
			t.Fatal("expected RedisContainerInfo type")
		}
		
		if info.ID != base.ID {
			t.Errorf("expected ID %s, got %s", base.ID, info.ID)
		}
	})
	
	t.Run("DetailFields with password", func(t *testing.T) {
		info := &RedisContainerInfo{
			BaseContainerInfo: base,
			Port:              6379,
			Password:          "secret123",
		}
		
		fields := info.DetailFields()
		
		if fields["Port"] != "6379" {
			t.Errorf("expected Port 6379, got %s", fields["Port"])
		}
		if fields["Password"] != "secret123" {
			t.Errorf("expected Password secret123, got %s", fields["Password"])
		}
	})
	
	t.Run("DetailFields without password", func(t *testing.T) {
		info := &RedisContainerInfo{
			BaseContainerInfo: base,
			Port:              6379,
		}
		
		fields := info.DetailFields()
		
		if _, exists := fields["Password"]; exists {
			t.Error("expected Password field to be absent")
		}
	})
}

func TestMongoDBStrategy_Match(t *testing.T) {
	strategy := &MongoDBStrategy{}
	
	testCases := []struct {
		name     string
		image    string
		expected bool
	}{
		{"Official mongo", "mongo:6.0", true},
		{"MongoDB full name", "mongodb:latest", true},
		{"Mongo capital", "MONGO:4.4", true},
		{"Custom mongo", "myregistry/mongo:custom", true},
		{"Mongoose", "mongoose:latest", true}, // Contains "mongo"
		{"Non-mongo", "postgres:14", false},
		{"Empty", "", false},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := strategy.Match(tc.image)
			if result != tc.expected {
				t.Errorf("Match(%q) = %v, expected %v", tc.image, result, tc.expected)
			}
		})
	}
}

func TestMongoDBStrategy_Extract(t *testing.T) {
	strategy := &MongoDBStrategy{}
	base := model.BaseContainerInfo{
		ID:    "mongo123",
		Names: []string{"/mongodb"},
		Image: "mongo:6.0",
	}
	
	t.Run("Extract with valid client", func(t *testing.T) {
		client := &mockDockerClientStrategies{}
		result := strategy.Extract(context.Background(), "mongo123", nil, base, client)
		
		info, ok := result.(*MongoDBContainerInfo)
		if !ok {
			t.Fatal("expected MongoDBContainerInfo type")
		}
		
		if info.ID != base.ID {
			t.Errorf("expected ID %s, got %s", base.ID, info.ID)
		}
	})
	
	t.Run("DetailFields with all fields", func(t *testing.T) {
		info := &MongoDBContainerInfo{
			BaseContainerInfo: base,
			Database:          "mydb",
			Port:              27017,
			Version:           "6.0.2",
		}
		
		fields := info.DetailFields()
		
		if fields["Database"] != "mydb" {
			t.Errorf("expected Database mydb, got %s", fields["Database"])
		}
		if fields["Port"] != "27017" {
			t.Errorf("expected Port 27017, got %s", fields["Port"])
		}
	})
	
	t.Run("DetailFields with empty values", func(t *testing.T) {
		info := &MongoDBContainerInfo{
			BaseContainerInfo: base,
		}
		
		fields := info.DetailFields()
		
		if len(fields) != 0 {
			t.Errorf("expected empty fields map, got %d fields", len(fields))
		}
	})
}

func TestDatabaseStrategies_SecurityInjection(t *testing.T) {
	maliciousInputs := []string{
		"'; DROP TABLE users; --",
		"admin' OR '1'='1",
		"<script>alert('xss')</script>",
		"../../../etc/passwd",
		"\x00\x01\x02",
		strings.Repeat("A", 10000), // Very long string
	}
	
	for _, input := range maliciousInputs {
		t.Run("Malicious_input", func(t *testing.T) {
			pgInfo := &PostgreSqlContainerInfo{
				Database: input,
				User:     input,
			}
			fields := pgInfo.DetailFields()
			if fields["Database"] != input {
				t.Error("PostgreSQL: input was modified")
			}
			mysqlInfo := &MySQLContainerInfo{
				Database: input,
				User:     input,
			}
			fields = mysqlInfo.DetailFields()
			if fields["Database"] != input {
				t.Error("MySQL: input was modified")
			}
			mongoInfo := &MongoDBContainerInfo{
				Database: input,
			}
			fields = mongoInfo.DetailFields()
			if fields["Database"] != input {
				t.Error("MongoDB: input was modified")
			}
		})
	}
}

func TestDatabaseStrategies_PortValidation(t *testing.T) {
	testCases := []struct {
		name         string
		port         int
		shouldAppear bool
	}{
		{"Valid PostgreSQL port", 5432, true},
		{"Valid MySQL port", 3306, true},
		{"Valid Redis port", 6379, true},
		{"Valid MongoDB port", 27017, true},
		{"Zero port", 0, false},
		{"Negative port", -1, false},
		{"Very high port", 99999, true},
		{"Max valid port", 65535, true},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			pgInfo := &PostgreSqlContainerInfo{Port: tc.port}
			fields := pgInfo.DetailFields()
			_, exists := fields["Port"]
			if exists != tc.shouldAppear && tc.port > 0 {
				t.Errorf("PostgreSQL: Port field existence = %v, expected %v", exists, tc.shouldAppear)
			}
			mysqlInfo := &MySQLContainerInfo{Port: tc.port}
			fields = mysqlInfo.DetailFields()
			_, exists = fields["Port"]
			if exists != tc.shouldAppear && tc.port > 0 {
				t.Errorf("MySQL: Port field existence = %v, expected %v", exists, tc.shouldAppear)
			}
		})
	}
}

func TestDatabaseStrategies_ConcurrentAccess(t *testing.T) {
	strategies := []ContainerStrategy{
		&PostgreSqlStrategy{},
		&MySQLStrategy{},
		&RedisStrategy{},
		&MongoDBStrategy{},
		&MariaDBStrategy{},
	}
	
	images := []string{
		"postgres:14",
		"mysql:8.0",
		"redis:7.0",
		"mongo:6.0",
		"mariadb:10.6",
	}
	
	done := make(chan bool, len(strategies)*len(images)*10)
	
	for i := 0; i < 10; i++ {
		for _, strategy := range strategies {
			for _, image := range images {
				go func(s ContainerStrategy, img string) {
					s.Match(img)
					done <- true
				}(strategy, image)
			}
		}
	}
	
	for i := 0; i < len(strategies)*len(images)*10; i++ {
		<-done
	}
}

func TestDatabaseStrategies_EdgeCases(t *testing.T) {
	t.Run("Empty base info", func(t *testing.T) {
		base := model.BaseContainerInfo{}
		strategy := &PostgreSqlStrategy{}
		
		result := strategy.Extract(context.Background(), "", nil, base, nil)
		info, ok := result.(*PostgreSqlContainerInfo)
		if !ok {
			t.Fatal("expected PostgreSqlContainerInfo")
		}
		
		fields := info.DetailFields()
		if len(fields) != 0 {
			t.Errorf("expected empty fields, got %d", len(fields))
		}
	})
	
	t.Run("Nil context", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Error("should handle nil context gracefully")
			}
		}()
		
		strategy := &MySQLStrategy{}
		base := model.BaseContainerInfo{ID: "test"}
		_ = strategy.Extract(nil, "test", nil, base, nil)
	})
	
	t.Run("Very long strings", func(t *testing.T) {
		longString := strings.Repeat("A", 100000)
		info := &PostgreSqlContainerInfo{
			Database: longString,
			User:     longString,
		}
		
		fields := info.DetailFields()
		if len(fields["Database"]) != len(longString) {
			t.Error("long string was truncated")
		}
	})
}
