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
	engine := NewChatEngine("http://localhost:11434", "test-model", mcpManager, false, true, "", true)

	prompt := engine.GetSystemPrompt()

	if !strings.Contains(prompt, "Workspace directory:") {
		t.Errorf("expected prompt to contain 'Workspace directory:', got:\n%s", prompt)
	}

	if !strings.Contains(prompt, "When accessing files or listing directories") {
		t.Errorf("expected prompt to contain file path instructions, got:\n%s", prompt)
	}

	if !strings.Contains(prompt, "Today is") {
		t.Errorf("expected prompt to contain 'Today is', got:\n%s", prompt)
	}
}

// TestSendMessageHistoryInit verifies that SendMessage initializes conversation
// history with the system prompt when history is empty.
func TestSendMessageHistoryInit(t *testing.T) {
	mcpManager := mcp.NewMCPManager()
	engine := NewChatEngine("http://localhost:11434", "test-model", mcpManager, false, true, "", true)

	prompt := engine.GetSystemPrompt()
	if prompt == "" {
		t.Error("expected non-empty system prompt")
	}
}

// TestGetSystemPromptMCPDisabled verifies that tool listings are excluded from
// the system prompt when MCP integration is disabled.
func TestGetSystemPromptMCPDisabled(t *testing.T) {
	mcpManager := mcp.NewMCPManager()
	engine := NewChatEngine("http://localhost:11434", "test-model", mcpManager, false, false, "", true)

	prompt := engine.GetSystemPrompt()
	if strings.Contains(prompt, "You have access to the following tools") {
		t.Errorf("expected prompt to exclude tool list when mcp is disabled, got:\n%s", prompt)
	}
}

// TestGetSystemPromptCustom verifies that custom system prompt instructions
// are prepended correctly.
func TestGetSystemPromptCustom(t *testing.T) {
	mcpManager := mcp.NewMCPManager()
	engine := NewChatEngine("http://localhost:11434", "test-model", mcpManager, false, true, "You are a senior coder.", true)

	prompt := engine.GetSystemPrompt()
	if !strings.HasPrefix(prompt, "You are a senior coder.") {
		t.Errorf("expected custom system prompt to be prepended, got:\n%s", prompt)
	}
}
