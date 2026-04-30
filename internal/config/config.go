package config

import (
	"os"
	"strconv"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	MinIO    MinIOConfig
	GRPC     GRPCConfig
	Agent    AgentConfig
}

type ServerConfig struct {
	Port string
	Mode string // debug / release
}

type DatabaseConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	DBName   string
	SSLMode  string
}

type MinIOConfig struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	UseSSL    bool
}

type GRPCConfig struct {
	DeviceServicePort    string
	DiagnosisServicePort string
	AgentServicePort     string
}

type AgentConfig struct {
	MaxConcurrentTasks int
	HeartbeatInterval  int // seconds
	TaskTimeout        int // seconds
}

func Load() *Config {
	return &Config{
		Server: ServerConfig{
			Port: getEnv("SERVER_PORT", "8080"),
			Mode: getEnv("SERVER_MODE", "debug"),
		},
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnvInt("DB_PORT", 5432),
			User:     getEnv("DB_USER", "postgres"),
			Password: getEnv("DB_PASSWORD", "postgres"),
			DBName:   getEnv("DB_NAME", "ultrasound"),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
		},
		MinIO: MinIOConfig{
			Endpoint:  getEnv("MINIO_ENDPOINT", "localhost:9000"),
			AccessKey: getEnv("MINIO_ACCESS_KEY", "minioadmin"),
			SecretKey: getEnv("MINIO_SECRET_KEY", "minioadmin"),
			Bucket:    getEnv("MINIO_BUCKET", "ultrasound-images"),
			UseSSL:    getEnvBool("MINIO_USE_SSL", false),
		},
		GRPC: GRPCConfig{
			DeviceServicePort:    getEnv("GRPC_DEVICE_PORT", ":50051"),
			DiagnosisServicePort: getEnv("GRPC_DIAGNOSIS_PORT", ":50052"),
			AgentServicePort:     getEnv("GRPC_AGENT_PORT", ":50053"),
		},
		Agent: AgentConfig{
			MaxConcurrentTasks: getEnvInt("AGENT_MAX_TASKS", 10),
			HeartbeatInterval:  getEnvInt("AGENT_HEARTBEAT_INTERVAL", 5),
			TaskTimeout:        getEnvInt("AGENT_TASK_TIMEOUT", 300),
		},
	}
}

func (c *DatabaseConfig) DSN() string {
	return "host=" + c.Host +
		" port=" + strconv.Itoa(c.Port) +
		" user=" + c.User +
		" password=" + c.Password +
		" dbname=" + c.DBName +
		" sslmode=" + c.SSLMode
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}
