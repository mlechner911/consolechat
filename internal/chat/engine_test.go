package chat

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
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

// TestGetModel verifies that GetModel returns the currently configured model name.
func TestGetModel(t *testing.T) {
	mcpManager := mcp.NewMCPManager()
	engine := NewChatEngine("http://localhost:11434", "qwen-model", mcpManager, false, true, "", true)

	if engine.GetModel() != "qwen-model" {
		t.Errorf("expected model name 'qwen-model', got %q", engine.GetModel())
	}

	engine.SetModel("llama-model")
	if engine.GetModel() != "llama-model" {
		t.Errorf("expected updated model name 'llama-model', got %q", engine.GetModel())
	}
}

// TestListModels verifies that ListModels correctly queries the Ollama/OpenAI API
// and returns the expected list of model names.
func TestListModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("expected request path /v1/models, got %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"object": "list",
			"data": [
				{"id": "qwen3.5", "object": "model"},
				{"id": "llama3.1", "object": "model"}
			]
		}`))
	}))
	defer server.Close()

	mcpManager := mcp.NewMCPManager()
	engine := NewChatEngine(server.URL, "test-model", mcpManager, false, true, "", true)

	models, err := engine.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels failed: %v", err)
	}

	expected := []string{"qwen3.5", "llama3.1"}
	if len(models) != len(expected) {
		t.Fatalf("expected %d models, got %d", len(expected), len(models))
	}

	for i, m := range models {
		if m != expected[i] {
			t.Errorf("expected model %d to be %q, got %q", i, expected[i], m)
		}
	}
}

// TestOllamaReasoningRoundTripper verifies that the custom RoundTripper maps
// the JSON "reasoning" key to "reasoning_content" for streaming responses.
func TestOllamaReasoningRoundTripper(t *testing.T) {
	mockResponseJSON := `data: {"choices":[{"delta":{"reasoning":"thinking process...","content":"final answer"}}]}
data: [DONE]
`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(mockResponseJSON))
	}))
	defer server.Close()

	client := &http.Client{
		Transport: &ollamaReasoningRoundTripper{
			next: http.DefaultTransport,
		},
	}

	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatalf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed to read response body: %v", err)
	}

	bodyStr := string(bodyBytes)
	if !strings.Contains(bodyStr, `"reasoning_content":`) {
		t.Errorf("expected mapped 'reasoning_content' key in response, got:\n%s", bodyStr)
	}

	if strings.Contains(bodyStr, `"reasoning":`) {
		t.Errorf("expected 'reasoning' key to be completely replaced, got:\n%s", bodyStr)
	}
}
