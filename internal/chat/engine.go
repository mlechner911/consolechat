package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sashabaranov/go-openai"
	"mlconsolechat/internal/mcp"
)

// ChatEngine manages the conversation session and orchestrates the tool calling loop.
type ChatEngine struct {
	client      *openai.Client
	modelName   string
	mcpManager  *mcp.MCPManager
	history     []openai.ChatCompletionMessage
	showMetrics bool
	mcpEnabled  bool
}

// NewChatEngine creates a new chat engine instance.
func NewChatEngine(ollamaHost, modelName string, mcpManager *mcp.MCPManager, showMetrics, mcpEnabled bool) *ChatEngine {
	config := openai.DefaultConfig("local-ollama")
	config.BaseURL = ollamaHost
	if !strings.HasSuffix(config.BaseURL, "/v1") {
		config.BaseURL = strings.TrimSuffix(config.BaseURL, "/") + "/v1"
	}

	client := openai.NewClientWithConfig(config)
	return &ChatEngine{
		client:      client,
		modelName:   modelName,
		mcpManager:  mcpManager,
		history:     make([]openai.ChatCompletionMessage, 0),
		showMetrics: showMetrics,
		mcpEnabled:  mcpEnabled,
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
	sb.WriteString(fmt.Sprintf("Workspace directory: %s\n", cwd))
	sb.WriteString(fmt.Sprintf("When accessing files or listing directories, always construct standard absolute paths starting with %s/ using forward slashes. Do not use commas to join paths.\n", cwd))

	// Inject current date and time in German matching "Heute ist" format
	currentTime := time.Now()
	var deWeekday string
	switch currentTime.Weekday() {
	case time.Sunday:
		deWeekday = "Sonntag"
	case time.Monday:
		deWeekday = "Montag"
	case time.Tuesday:
		deWeekday = "Dienstag"
	case time.Wednesday:
		deWeekday = "Mittwoch"
	case time.Thursday:
		deWeekday = "Donnerstag"
	case time.Friday:
		deWeekday = "Freitag"
	case time.Saturday:
		deWeekday = "Samstag"
	}

	var deMonth string
	switch currentTime.Month() {
	case time.January:
		deMonth = "Januar"
	case time.February:
		deMonth = "Februar"
	case time.March:
		deMonth = "März"
	case time.April:
		deMonth = "April"
	case time.May:
		deMonth = "Mai"
	case time.June:
		deMonth = "Juni"
	case time.July:
		deMonth = "Juli"
	case time.August:
		deMonth = "August"
	case time.September:
		deMonth = "September"
	case time.October:
		deMonth = "Oktober"
	case time.November:
		deMonth = "November"
	case time.December:
		deMonth = "Dezember"
	}

	sb.WriteString(fmt.Sprintf("Heute ist %s, der %d. %s %d (Systemzeit: %s).\n",
		deWeekday, currentTime.Day(), deMonth, currentTime.Year(), currentTime.Format("15:04:05 MST")))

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
		resp, err := e.client.CreateChatCompletion(ctx, req)
		duration := time.Since(startTime)
		if err != nil {
			return fmt.Errorf("Ollama request failed: %w", err)
		}

		if e.showMetrics {
			promptTokens := resp.Usage.PromptTokens
			completionTokens := resp.Usage.CompletionTokens
			tps := 0.0
			if duration.Seconds() > 0 {
				tps = float64(completionTokens) / duration.Seconds()
			}
			PrintSystem(fmt.Sprintf("📊 [Metrics]: Time: %.2fs | Prompt: %d t | Eval: %d t | Speed: %.1f t/s",
				duration.Seconds(), promptTokens, completionTokens, tps))
		}

		if len(resp.Choices) == 0 {
			return fmt.Errorf("Ollama returned zero completion choices")
		}

		assistantMsg := resp.Choices[0].Message

		// We MUST store the assistant's message in the history.
		// If it contains tool calls, the API needs this message to precede the tool output messages.
		e.history = append(e.history, assistantMsg)

		// Case A: Model returned a text response (no tool calls), we are done!
		if len(assistantMsg.ToolCalls) == 0 {
			if assistantMsg.Content != "" {
				PrintAssistant("\n🤖 Assistant: ")
				fmt.Println(assistantMsg.Content)
			}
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

// Helpers for printing colored text to the console.
func PrintUser(msg string) {
	fmt.Printf("\033[32;1m%s\033[0m", msg) // Bold Green
}

func PrintAssistant(msg string) {
	fmt.Printf("\033[34;1m%s\033[0m", msg) // Bold Blue
}

func PrintSystem(msg string) {
	fmt.Printf("\033[36m%s\033[0m\n", msg) // Cyan
}

func PrintError(msg string) {
	fmt.Printf("\033[31;1m%s\033[0m\n", msg) // Bold Red
}

// SetModel dynamically switches the active Ollama model.
func (e *ChatEngine) SetModel(modelName string) {
	e.modelName = modelName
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
