package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds all runtime settings. Values can be changed with environment
// variables; see README.md.
type Config struct {
	Port          string
	DataDir       string
	ModelPath     string
	ORTLibPath    string
	WebDir        string
	InputSize     int
	ConfThreshold float32
	IOUThreshold  float32
	MaxUploadMB   int64
	NeonURL       string
}

func Load() Config {
	loadDotEnv()
	cfg := Config{
		Port:          env("PORT", "8080"),
		DataDir:       env("DATA_DIR", "data"),
		ModelPath:     env("MODEL_PATH", filepath.Join("models", "yolov8n.onnx")),
		ORTLibPath:    os.Getenv("ORT_LIB_PATH"),
		WebDir:        env("WEB_DIR", "web"),
		InputSize:     envInt("INPUT_SIZE", 640),
		ConfThreshold: float32(envFloat("CONF_THRESHOLD", 0.25)),
		IOUThreshold:  float32(envFloat("IOU_THRESHOLD", 0.45)),
		MaxUploadMB:   int64(envInt("MAX_UPLOAD_MB", 20)),
		NeonURL:       findNeonURL(),
	}
	if cfg.ORTLibPath == "" {
		cfg.ORTLibPath = findORTLib()
	}
	return cfg
}

// findORTLib picks the first onnxruntime shared library found in lib/onnxruntime.
func findORTLib() string {
	patterns := []string{
		filepath.Join("lib", "onnxruntime", "libonnxruntime.so*"),
		filepath.Join("lib", "onnxruntime", "libonnxruntime*.dylib"),
		filepath.Join("lib", "onnxruntime", "onnxruntime.dll"),
	}
	for _, p := range patterns {
		matches, err := filepath.Glob(p)
		if err == nil && len(matches) > 0 {
			return matches[0]
		}
	}
	return filepath.Join("lib", "onnxruntime", "libonnxruntime.so")
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envFloat(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}

// loadDotEnv reads a .env file in the working directory and sets variables
// that are not already present in the environment.
func loadDotEnv() {
	data, err := os.ReadFile(".env")
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.Index(line, "=")
		if i < 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		val = strings.Trim(val, `"'`)
		if key == "" {
			continue
		}
		if os.Getenv(key) == "" {
			os.Setenv(key, val)
		}
	}
}

// findNeonURL looks for a Postgres/Neon connection URL in the environment.
func findNeonURL() string {
	candidates := []string{
		"NEON_DATABASE_URL", "NEON_URL", "NEON_POSTGRES_URL",
		"DATABASE_URL", "POSTGRES_URL", "POSTGRESQL_URL",
		"DB_URL", "PG_URL", "PG_DATABASE_URL",
	}
	for _, k := range candidates {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	for _, e := range os.Environ() {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(parts[0]))
		val := strings.TrimSpace(parts[1])
		if !strings.HasPrefix(val, "postgres") {
			continue
		}
		if strings.Contains(key, "NEON") || strings.Contains(key, "DATABASE") ||
			strings.Contains(key, "POSTGRES") || strings.Contains(key, "PG") {
			return val
		}
	}
	return ""
}
