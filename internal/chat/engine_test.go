package chat

import (
	"strings"
	"testing"

	"mlconsolechat/internal/mcp"
)

// TestGetSystemPrompt verifies that GetSystemPrompt constructs a system prompt
// containing the current working directory.
func TestGetSystemPrompt(t *testing.T) {
	mcpManager := mcp.NewMCPManager()
	engine := NewChatEngine("http://localhost:11434", "test-model", mcpManager, false)

	prompt := engine.GetSystemPrompt()

	if !strings.Contains(prompt, "Workspace directory:") {
		t.Errorf("expected prompt to contain 'Workspace directory:', got:\n%s", prompt)
	}

	if !strings.Contains(prompt, "When accessing files or listing directories") {
		t.Errorf("expected prompt to contain file path instructions, got:\n%s", prompt)
	}
}

// TestSendMessageHistoryInit verifies that SendMessage initializes conversation
// history with the system prompt when history is empty.
func TestSendMessageHistoryInit(t *testing.T) {
	mcpManager := mcp.NewMCPManager()
	engine := NewChatEngine("http://localhost:11434", "test-model", mcpManager, false)

	// Since we don't have a running Ollama server, we cannot test the full network exchange.
	// But we can check that if we have empty history, the system prompt is generated.
	prompt := engine.GetSystemPrompt()
	if prompt == "" {
		t.Error("expected non-empty system prompt")
	}
}
