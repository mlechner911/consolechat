package config

import (
	"encoding/json"
	"fmt"
	"os"
)

// Config represents the application configuration.
type Config struct {
	Ollama       OllamaConfig            `json:"ollama"`
	MCPServers   map[string]ServerConfig `json:"mcp_servers"`
	ShowMetrics  bool                    `json:"show_metrics"`
	MCPEnabled   *bool                   `json:"mcp_enabled,omitempty"`
	SystemPrompt string                  `json:"system_prompt,omitempty"`
	ShowThinking *bool                   `json:"show_thinking,omitempty"`
}

// OllamaConfig holds configuration details for the Ollama server.
type OllamaConfig struct {
	Host  string `json:"host"`
	Model string `json:"model"`
}

// ServerConfig defines the command and parameters to start an MCP server.
type ServerConfig struct {
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
	Enabled *bool             `json:"enabled,omitempty"`
	Token   string            `json:"token,omitempty"`
}

// IsMCPEnabled returns true if MCP integration is globally enabled (defaults to true).
func (c *Config) IsMCPEnabled() bool {
	if c.MCPEnabled == nil {
		return true
	}
	return *c.MCPEnabled
}

// IsShowThinking returns true if thinking blocks should be displayed (defaults to true).
func (c *Config) IsShowThinking() bool {
	if c.ShowThinking == nil {
		return true
	}
	return *c.ShowThinking
}

// IsEnabled returns true if this specific MCP server is enabled (defaults to true).
func (s ServerConfig) IsEnabled() bool {
	if s.Enabled == nil {
		return true
	}
	return *s.Enabled
}

// Default config content.
const defaultConfigContent = `{
  "ollama": {
    "host": "http://localhost:11434",
    "model": "qwen2.5-coder:14b"
  },
  "mcp_enabled": true,
  "show_thinking": true,
  "system_prompt": "You are a helpful coding assistant. Be concise.",
  "mcp_servers": {
    "filesystem": {
      "command": "npx",
      "args": [
        "-y",
        "@modelcontextprotocol/server-filesystem",
        "/Users/mlc/mlconsolechat"
      ],
      "env": {},
      "enabled": true
    }
  }
}`

// LoadConfig loads the config from the given file path.
// If the path is "config.json" and the file does not exist, a default config will be created.
func LoadConfig(path string) (*Config, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if path == "config.json" {
			err = os.WriteFile(path, []byte(defaultConfigContent), 0o644)
			if err != nil {
				return nil, fmt.Errorf("failed to create default config file: %w", err)
			}
			fmt.Printf("📝 Created default config.json in the current directory.\n")
		} else {
			return nil, fmt.Errorf("config file not found at: %s", path)
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Apply default values if fields are missing
	if cfg.Ollama.Host == "" {
		cfg.Ollama.Host = "http://localhost:11434"
	}
	if cfg.Ollama.Model == "" {
		cfg.Ollama.Model = "qwen2.5-coder:14b"
	}
	if cfg.MCPServers == nil {
		cfg.MCPServers = make(map[string]ServerConfig)
	}

	return &cfg, nil
}

// SaveConfig writes the given Config struct back to the file path as indented JSON.
func SaveConfig(path string, cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}
	err = os.WriteFile(path, data, 0o644)
	if err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}
	return nil
}
