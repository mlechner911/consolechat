package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSaveAndLoadConfig verifies that config files can be saved to disk
// and successfully loaded back with identical values.
func TestSaveAndLoadConfig(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.json")
	mcpEnabled := false
	showThinking := false

	originalCfg := &Config{
		Ollama: OllamaConfig{
			Host:  "http://localhost:9999",
			Model: "test-model-abc",
		},
		MCPServers: map[string]ServerConfig{
			"test-server": {
				Command: "node",
				Args:    []string{"index.js"},
				URL:     "http://localhost:5000/sse",
			},
		},
		ShowMetrics:  true,
		MCPEnabled:   &mcpEnabled,
		ShowThinking: &showThinking,
	}

	// Save config
	err = SaveConfig(configPath, originalCfg)
	if err != nil {
		t.Fatalf("failed to save config: %v", err)
	}

	// Load config back
	loadedCfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	// Validate loaded configuration properties
	if loadedCfg.Ollama.Host != originalCfg.Ollama.Host {
		t.Errorf("expected host %s, got %s", originalCfg.Ollama.Host, loadedCfg.Ollama.Host)
	}
	if loadedCfg.Ollama.Model != originalCfg.Ollama.Model {
		t.Errorf("expected model %s, got %s", originalCfg.Ollama.Model, loadedCfg.Ollama.Model)
	}
	if loadedCfg.IsMCPEnabled() != originalCfg.IsMCPEnabled() {
		t.Errorf("expected mcp_enabled %t, got %t", originalCfg.IsMCPEnabled(), loadedCfg.IsMCPEnabled())
	}
	if loadedCfg.IsShowThinking() != originalCfg.IsShowThinking() {
		t.Errorf("expected show_thinking %t, got %t", originalCfg.IsShowThinking(), loadedCfg.IsShowThinking())
	}
	if loadedCfg.ShowMetrics != originalCfg.ShowMetrics {
		t.Errorf("expected show_metrics %t, got %t", originalCfg.ShowMetrics, loadedCfg.ShowMetrics)
	}

	srv, exists := loadedCfg.MCPServers["test-server"]
	if !exists {
		t.Fatalf("expected test-server to exist in loaded config")
	}
	if srv.Command != "node" || srv.Args[0] != "index.js" || srv.URL != "http://localhost:5000/sse" {
		t.Errorf("loaded server configuration mismatch: %+v", srv)
	}
}
