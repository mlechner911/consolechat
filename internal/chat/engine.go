package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sashabaranov/go-openai"
	"mlconsolechat/internal/mcp"
)

// ChatEngine manages the conversation session and orchestrates the tool calling loop.
type ChatEngine struct {
	client       *openai.Client
	modelName    string
	mcpManager   *mcp.MCPManager
	history      []openai.ChatCompletionMessage
	showMetrics  bool
	mcpEnabled   bool
	systemPrompt string
	showThinking bool
}

// NewChatEngine creates a new chat engine instance.
func NewChatEngine(ollamaHost, modelName string, mcpManager *mcp.MCPManager, showMetrics, mcpEnabled bool, systemPrompt string, showThinking bool) *ChatEngine {
	config := openai.DefaultConfig("local-ollama")
	config.BaseURL = ollamaHost
	if !strings.HasSuffix(config.BaseURL, "/v1") {
		config.BaseURL = strings.TrimSuffix(config.BaseURL, "/") + "/v1"
	}
	config.HTTPClient = &http.Client{
		Transport: &ollamaReasoningRoundTripper{
			next: http.DefaultTransport,
		},
	}

	client := openai.NewClientWithConfig(config)
	return &ChatEngine{
		client:       client,
		modelName:    modelName,
		mcpManager:   mcpManager,
		history:      make([]openai.ChatCompletionMessage, 0),
		showMetrics:  showMetrics,
		mcpEnabled:   mcpEnabled,
		systemPrompt: systemPrompt,
		showThinking: showThinking,
	}
}

// MapMCPToolsToOpenAI converts registered MCP tools into OpenAI tool definitions.
func (e *ChatEngine) MapMCPToolsToOpenAI() []openai.Tool {
	mcpTools := e.mcpManager.GetTools()
	openAITools := make([]openai.Tool, 0, len(mcpTools))

	for _, t := range mcpTools {
		if t == nil {
			continue
		}
		openAITools = append(openAITools, openai.Tool{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.InputSchema,
			},
		})
	}
	return openAITools
}

// GetSystemPrompt constructs the initial system prompt containing the current workspace context,
// the current date and time, and a listing of all available tools.
func (e *ChatEngine) GetSystemPrompt() string {
	cwd, _ := os.Getwd()
	var sb strings.Builder

	// Prepend custom system prompt context if configured
	if e.systemPrompt != "" {
		sb.WriteString(e.systemPrompt)
		sb.WriteString("\n\n")
	}

	sb.WriteString(fmt.Sprintf("Workspace directory: %s\n", cwd))
	sb.WriteString(fmt.Sprintf("When accessing files or listing directories, always construct standard absolute paths starting with %s/ using forward slashes. Do not use commas to join paths.\n", cwd))

	// Inject current date and time in English format
	currentTime := time.Now()
	sb.WriteString(fmt.Sprintf("Today is %s, %s %d, %d (System Time: %s).\n",
		currentTime.Weekday().String(),
		currentTime.Month().String(),
		currentTime.Day(),
		currentTime.Year(),
		currentTime.Format("15:04:05 MST")))

	if e.mcpEnabled {
		mcpTools := e.mcpManager.GetTools()
		if len(mcpTools) > 0 {
			sb.WriteString("\nYou have access to the following tools:\n")
			for _, t := range mcpTools {
				if t == nil {
					continue
				}
				sb.WriteString(fmt.Sprintf("- %s: %s\n", t.Name, t.Description))
			}
			sb.WriteString("\nYou can call these tools using your native tool calling capability when needed.\n")
		}
	}
	return sb.String()
}

// SendMessage sends a user message and handles the tool execution loop.
func (e *ChatEngine) SendMessage(ctx context.Context, input string) error {
	// If history is empty, inject a system prompt containing the workspace context and tool listing
	if len(e.history) == 0 {
		e.history = append(e.history, openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleSystem,
			Content: e.GetSystemPrompt(),
		})
	}

	// 1. Add user's message to conversation history
	e.history = append(e.history, openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: input,
	})

	// 2. Fetch current tools if MCP integration is active
	var openAITools []openai.Tool
	if e.mcpEnabled {
		openAITools = e.MapMCPToolsToOpenAI()
	}

	// 3. Enter the tool loop. LLMs can call tools multiple times or in sequence.
	for {
		req := openai.ChatCompletionRequest{
			Model:    e.modelName,
			Messages: e.history,
		}

		if len(openAITools) > 0 {
			req.Tools = openAITools
		}

		startTime := time.Now()
		stream, err := e.client.CreateChatCompletionStream(ctx, req)
		if err != nil {
			return fmt.Errorf("Ollama stream request failed: %w", err)
		}

		var fullContent strings.Builder
		var fullReasoning strings.Builder
		var toolCalls []openai.ToolCall
		var finalUsage *openai.Usage

		inThinkingBlock := false
		assistantLabelPrinted := false
		thinkingLabelPrinted := false

		for {
			response, err := stream.Recv()
			if err == io.EOF {
				break
			}
			if err != nil {
				stream.Close()
				return fmt.Errorf("stream error: %w", err)
			}

			if response.Usage != nil {
				finalUsage = response.Usage
			}

			if len(response.Choices) == 0 {
				continue
			}

			choice := response.Choices[0]
			delta := choice.Delta

			// Accumulate tool calls if any
			if len(delta.ToolCalls) > 0 {
				for _, tc := range delta.ToolCalls {
					if tc.Index == nil {
						continue
					}
					idx := *tc.Index
					for len(toolCalls) <= idx {
						toolCalls = append(toolCalls, openai.ToolCall{})
					}
					if tc.ID != "" {
						toolCalls[idx].ID = tc.ID
					}
					if tc.Type != "" {
						toolCalls[idx].Type = tc.Type
					}
					if tc.Function.Name != "" {
						toolCalls[idx].Function.Name = tc.Function.Name
					}
					if tc.Function.Arguments != "" {
						toolCalls[idx].Function.Arguments += tc.Function.Arguments
					}
				}
			}

			// Handle dedicated reasoning_content block (DeepSeek API format)
			if delta.ReasoningContent != "" {
				fullReasoning.WriteString(delta.ReasoningContent)
				if e.showThinking {
					if !thinkingLabelPrinted {
						PrintThinking("\n💭 [Thinking]:")
						thinkingLabelPrinted = true
					}
					fmt.Print(delta.ReasoningContent)
				}
				continue
			}

			// Handle regular content (which might contain <think> tags from DeepSeek R1 local)
			if delta.Content != "" {
				text := delta.Content

				// Handle entering <think> tag
				if strings.Contains(text, "<think>") {
					parts := strings.SplitN(text, "<think>", 2)
					before := parts[0]
					after := parts[1]

					if before != "" {
						fullContent.WriteString(before)
						if !assistantLabelPrinted {
							PrintAssistant("\n🤖 Assistant: ")
							assistantLabelPrinted = true
						}
						fmt.Print(before)
					}

					inThinkingBlock = true
					text = after
				}

				// Handle exiting </think> tag
				if strings.Contains(text, "</think>") {
					parts := strings.SplitN(text, "</think>", 2)
					inside := parts[0]
					after := parts[1]

					if inside != "" {
						fullReasoning.WriteString(inside)
						if e.showThinking {
							if !thinkingLabelPrinted {
								PrintThinking("\n💭 [Thinking]:")
								thinkingLabelPrinted = true
							}
							fmt.Print(inside)
						}
					}

					inThinkingBlock = false
					text = after
				}

				if text != "" {
					if inThinkingBlock {
						fullReasoning.WriteString(text)
						if e.showThinking {
							if !thinkingLabelPrinted {
								PrintThinking("\n💭 [Thinking]:")
								thinkingLabelPrinted = true
							}
							fmt.Print(text)
						}
					} else {
						fullContent.WriteString(text)
						if !assistantLabelPrinted {
							PrintAssistant("\n🤖 Assistant: ")
							assistantLabelPrinted = true
						}
						fmt.Print(text)
					}
				}
			}
		}
		stream.Close()
		duration := time.Since(startTime)

		// Print trailing newlines if we printed assistant output or thinking block
		if assistantLabelPrinted || thinkingLabelPrinted {
			fmt.Println()
		}

		if e.showMetrics {
			promptTokens := 0
			completionTokens := (len(fullContent.String()) + len(fullReasoning.String())) / 4
			if finalUsage != nil {
				promptTokens = finalUsage.PromptTokens
				completionTokens = finalUsage.CompletionTokens
			}
			tps := 0.0
			if duration.Seconds() > 0 {
				tps = float64(completionTokens) / duration.Seconds()
			}
			PrintSystem(fmt.Sprintf("📊 [Metrics]: Time: %.2fs | Prompt: %d t | Eval: %d t | Speed: %.1f t/s",
				duration.Seconds(), promptTokens, completionTokens, tps))
		}

		// Reconstruct the message to append to history
		assistantMsg := openai.ChatCompletionMessage{
			Role:             openai.ChatMessageRoleAssistant,
			Content:          fullContent.String(),
			ReasoningContent: fullReasoning.String(),
			ToolCalls:        toolCalls,
		}
		e.history = append(e.history, assistantMsg)

		// Case A: Model returned a text response (no tool calls), we are done!
		if len(assistantMsg.ToolCalls) == 0 {
			break
		}

		// Case B: Model returned tool call requests. Process all of them.
		for _, tc := range assistantMsg.ToolCalls {
			if tc.Type != openai.ToolTypeFunction {
				continue
			}

			PrintSystem(fmt.Sprintf("\n⚙️  [System]: Model requested tool '%s' with arguments: %s", tc.Function.Name, tc.Function.Arguments))

			// Parse tool arguments
			var args map[string]any
			if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
				args = make(map[string]any) // default to empty map on error
			}

			// Invoke the tool via MCP server
			result, err := e.mcpManager.CallTool(ctx, tc.Function.Name, args)

			var toolOutput string
			if err != nil {
				toolOutput = fmt.Sprintf("Error invoking tool: %v", err)
				PrintError(fmt.Sprintf("❌ Error: %s", toolOutput))
			} else {
				// Concatenate text contents
				var sb strings.Builder
				for _, content := range result.Content {
					switch c := content.(type) {
					case *sdk.TextContent:
						sb.WriteString(c.Text)
					default:
						// Try to marshal any other media/object type to JSON
						data, err := json.Marshal(c)
						if err == nil {
							sb.Write(data)
						} else {
							sb.WriteString(fmt.Sprintf("%v", c))
						}
					}
				}
				toolOutput = sb.String()

				if toolOutput == "" && result.IsError {
					toolOutput = "Error: Tool execution failed"
				}

				PrintSystem(fmt.Sprintf("✅ [System]: Tool '%s' execution finished (%d bytes returned).", tc.Function.Name, len(toolOutput)))
			}

			// Append the tool result back into the history
			e.history = append(e.history, openai.ChatCompletionMessage{
				Role:       openai.ChatMessageRoleTool,
				Content:    toolOutput,
				ToolCallID: tc.ID,
			})
		}
	}

	return nil
}

// SetModel dynamically switches the active Ollama model.
func (e *ChatEngine) SetModel(modelName string) {
	e.modelName = modelName
}

// GetModel returns the currently active Ollama model name.
func (e *ChatEngine) GetModel() string {
	return e.modelName
}

// ToggleMetrics toggles the display of performance metrics and returns the new state.
func (e *ChatEngine) ToggleMetrics() bool {
	e.showMetrics = !e.showMetrics
	return e.showMetrics
}

// ClearHistory resets the conversation history.
func (e *ChatEngine) ClearHistory() {
	e.history = make([]openai.ChatCompletionMessage, 0)
}

// SetHistory replaces the conversation history with the given messages.
func (e *ChatEngine) SetHistory(messages []openai.ChatCompletionMessage) {
	e.history = messages
}

// SetMCPEnabled dynamically toggles MCP tool execution status.
func (e *ChatEngine) SetMCPEnabled(enabled bool) {
	e.mcpEnabled = enabled
}

// IsMCPEnabled returns true if MCP integration is currently active.
func (e *ChatEngine) IsMCPEnabled() bool {
	return e.mcpEnabled
}

// SetSystemPrompt updates the custom system prompt instructions and resets history index 0 if it exists.
func (e *ChatEngine) SetSystemPrompt(prompt string) {
	e.systemPrompt = prompt
	if len(e.history) > 0 && e.history[0].Role == openai.ChatMessageRoleSystem {
		e.history[0].Content = e.GetSystemPrompt()
	}
}

// GetCustomSystemPrompt returns the configured custom system prompt instructions.
func (e *ChatEngine) GetCustomSystemPrompt() string {
	return e.systemPrompt
}

// SetShowThinking dynamically toggles the display of thinking/reasoning blocks.
func (e *ChatEngine) SetShowThinking(show bool) {
	e.showThinking = show
}

// IsShowThinking returns true if thinking/reasoning blocks are currently visible.
func (e *ChatEngine) IsShowThinking() bool {
	return e.showThinking
}

// ListModels queries the Ollama server and returns a list of installed model names.
func (e *ChatEngine) ListModels(ctx context.Context) ([]string, error) {
	list, err := e.client.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(list.Models))
	for _, m := range list.Models {
		names = append(names, m.ID)
	}
	return names, nil
}
