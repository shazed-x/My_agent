package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	BaseURL       string `json:"base_url"`
	OllamaURL     string `json:"ollama_url,omitempty"`
	Model         string `json:"model"`
	Workspace     string `json:"workspace"`
	MaxIterations int    `json:"max_iterations"`
}

func Path() string {
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "MyAgent", "config.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "my-agent", "config.json")
}

func Load() Config {
	cfg := Config{BaseURL: "", Model: "coder", MaxIterations: 32}
	data, err := os.ReadFile(Path())
	if err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = os.Getenv("GPU_AGENT_BASE_URL")
	}
	if cfg.OllamaURL == "" && strings.HasSuffix(strings.TrimRight(cfg.BaseURL, "/"), "/v1") {
		cfg.OllamaURL = strings.TrimSuffix(strings.TrimRight(cfg.BaseURL, "/"), "/v1") + "/ollama"
	}
	if cfg.Model == "" {
		cfg.Model = "coder"
	}
	if model := os.Getenv("GPU_AGENT_MODEL"); model != "" {
		cfg.Model = model
	}
	if cfg.MaxIterations < 1 {
		cfg.MaxIterations = 32
	}
	if n, err := strconv.Atoi(os.Getenv("GPU_AGENT_MAX_ITERATIONS")); err == nil && n > 0 {
		cfg.MaxIterations = n
	}
	if workspace := os.Getenv("GPU_AGENT_WORKSPACE"); workspace != "" {
		cfg.Workspace = workspace
	}
	return cfg
}

func Save(cfg Config) error {
	path := Path()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0600)
}
