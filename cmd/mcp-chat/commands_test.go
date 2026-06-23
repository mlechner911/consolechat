package main

import (
	"context"
	"os"
	"testing"

	"mlconsolechat/internal/chat"
	"mlconsolechat/internal/config"
	"mlconsolechat/internal/mcp"
)

func TestHandleSlashCommandModel(t *testing.T) {
	// Create a temporary config file
	tmpFile, err := os.CreateTemp("", "config_test_*.json")
	if err != nil {
		t.Fatalf("failed to create temp config file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	// Write initial config
	initialConfig := `{
		"ollama": {
			"host": "http://localhost:11434",
			"model": "qwen2.5-coder:14b"
		}
	}`
	if _, err := tmpFile.Write([]byte(initialConfig)); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}
	tmpFile.Close()

	cfg, err := config.LoadConfig(tmpFile.Name())
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	mcpManager := mcp.NewMCPManager()
	engine := chat.NewChatEngine("http://localhost:11434", "qwen2.5-coder:14b", mcpManager, false, true, "", true)

	// Execute /model slash command
	exit := handleSlashCommand(context.Background(), "/model llama3.1", engine, mcpManager, cfg, tmpFile.Name())
	if exit {
		t.Error("expected exit to be false")
	}

	// Verify model name was updated in the engine
	if engine.GetModel() != "llama3.1" {
		t.Errorf("expected model name to switch to 'llama3.1', got %q", engine.GetModel())
	}
}
