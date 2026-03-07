package config

import (
	"os"
	"strings"
)

type Config struct {
	ListenAddr         string
	PostgresURL        string
	TemporalAddress    string
	TemporalNamespace  string
	AnthropicAPIKey    string
	PythonJobsImage    string
	PythonJobsWorkRoot string
	SummarizerImage    string
	SummaryWorkRoot    string
	HlidacAPIURL       string
	HlidacAPIKey       string
	ReadOnly           bool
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
		SummarizerImage:    getenv("SUMMARIZER_IMAGE", ""),
		SummaryWorkRoot:    getenv("SUMMARY_WORK_ROOT", "/tmp/nku26-summary"),
		HlidacAPIURL:       getenv("HLIDAC_API_URL", "https://api.hlidacstatu.cz"),
		HlidacAPIKey:       getenv("HLIDAC_API_KEY", ""),
		ReadOnly:           getenvBool("API_READ_ONLY", false),
	}
}

func getenv(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}

func getenvBool(k string, fallback bool) bool {
	v, ok := os.LookupEnv(k)
	if !ok {
		return fallback
	}

	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
