package config

import "os"

type Config struct {
	ListenAddr         string
	PostgresURL        string
	TemporalAddress    string
	TemporalNamespace  string
	AnthropicAPIKey    string
	PythonJobsImage    string
	PythonJobsWorkRoot string
}

func FromEnv() Config {
	return Config{
		ListenAddr:         getenv("API_LISTEN_ADDR", ":8080"),
		PostgresURL:        getenv("POSTGRES_URL", "postgres://postgres:postgres@postgres:5432/nku26?sslmode=disable"),
		TemporalAddress:    getenv("TEMPORAL_ADDRESS", "temporal:7233"),
		TemporalNamespace:  getenv("TEMPORAL_NAMESPACE", "default"),
		AnthropicAPIKey:    getenv("ANTHROPIC_API_KEY", ""),
		PythonJobsImage:    getenv("PYTHON_JOBS_IMAGE", "nku26-jobs:local"),
		PythonJobsWorkRoot: getenv("PYTHON_JOBS_WORK_ROOT", "/tmp/nku26-jobs"),
	}
}

func getenv(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
