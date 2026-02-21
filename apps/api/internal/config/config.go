package config

import "os"

type Config struct {
	ListenAddr         string
	PostgresURL        string
	NATSURL            string
	NATSStream         string
	TemporalAddress    string
	TemporalNamespace  string
	OTLPGRPCEndpoint   string
	PythonJobsImage    string
	PythonJobsWorkRoot string
}

func FromEnv() Config {
	return Config{
		ListenAddr:         getenv("API_LISTEN_ADDR", ":8080"),
		PostgresURL:        getenv("POSTGRES_URL", "postgres://postgres:postgres@postgres:5432/nku26?sslmode=disable"),
		NATSURL:            getenv("NATS_URL", "nats://nats:4222"),
		NATSStream:         getenv("NATS_STREAM", "JOBS"),
		TemporalAddress:    getenv("TEMPORAL_ADDRESS", "temporal:7233"),
		TemporalNamespace:  getenv("TEMPORAL_NAMESPACE", "default"),
		OTLPGRPCEndpoint:   getenv("OTEL_EXPORTER_OTLP_ENDPOINT", "otel-collector:4317"),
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
