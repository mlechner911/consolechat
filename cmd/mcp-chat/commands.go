package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sashabaranov/go-openai"
	"mlconsolechat/internal/chat"
	"mlconsolechat/internal/config"
	"mlconsolechat/internal/mcp"
)

// handleSlashCommand parses and executes internal CLI commands.
// Returns true if the program should exit, false otherwise.
func handleSlashCommand(ctx context.Context, input string, engine *chat.ChatEngine, mcpManager *mcp.MCPManager, cfg *config.Config, configPath string) bool {
	parts := strings.Fields(input)
	if len(parts) == 0 {
		return false
	}
	cmd := strings.ToLower(parts[0])

	switch cmd {
	case "/exit", "/quit":
		fmt.Println("👋 Goodbye!")
		return true
	case "/help":
		fmt.Println("\033[36m📋 Available Slash Commands:\033[0m")
		fmt.Println("  /model <name>  - Switch active Ollama model dynamically")
		fmt.Println("  /metrics       - Toggle displaying generation speed & tokens metrics")
		fmt.Println("  /servers       - List all connected local and remote MCP servers")
		fmt.Println("  /prompts       - List all available MCP prompts")
		fmt.Println("  /prompt <name> - Load a prompt template context (args: key=val)")
		fmt.Println("  /system [text] - View or set custom system prompt instructions permanently")
		fmt.Println("  /thinking      - Toggle display of thinking/reasoning blocks dynamically")
		fmt.Println("  /enablemcp     - Enable MCP tools integration dynamically and persist to config")
		fmt.Println("  /disablemcp    - Disable MCP tools integration dynamically and persist to config")
		fmt.Println("  /reset         - Clear conversation history and reset context")
		fmt.Println("  /clear         - Same as /reset")
		fmt.Println("  /help          - Show this help list")
		fmt.Println("  /exit, /quit   - Exit the application")
	case "/system":
		if len(parts) < 2 {
			currentPrompt := engine.GetCustomSystemPrompt()
			if currentPrompt == "" {
				chat.PrintSystem("📝 No custom system prompt is configured. (Using default workspace and date instructions)")
			} else {
				chat.PrintSystem(fmt.Sprintf("📝 Current custom system prompt:\n%s", currentPrompt))
			}
			return false
		}
		newPrompt := strings.Join(parts[1:], " ")
		engine.SetSystemPrompt(newPrompt)
		cfg.SystemPrompt = newPrompt
		if err := config.SaveConfig(configPath, cfg); err != nil {
			chat.PrintError(fmt.Sprintf("❌ Failed to save config: %v", err))
		} else {
			chat.PrintSystem("📝 Custom system prompt updated and saved to config.json (applied instantly to conversation history!)")
		}
	case "/thinking":
		newState := !engine.IsShowThinking()
		engine.SetShowThinking(newState)
		cfg.ShowThinking = &newState
		if err := config.SaveConfig(configPath, cfg); err != nil {
			chat.PrintError(fmt.Sprintf("❌ Failed to save config: %v", err))
		} else {
			if newState {
				chat.PrintSystem("💭 Thinking blocks: ENABLED (saved to config.json)")
			} else {
				chat.PrintSystem("💭 Thinking blocks: DISABLED (saved to config.json)")
			}
		}
	case "/enablemcp":
		engine.SetMCPEnabled(true)
		val := true
		cfg.MCPEnabled = &val
		if err := config.SaveConfig(configPath, cfg); err != nil {
			chat.PrintError(fmt.Sprintf("❌ Failed to save config: %v", err))
		} else {
			chat.PrintSystem("🔌 MCP Integration: ENABLED (saved to config.json)")
		}
	case "/disablemcp":
		engine.SetMCPEnabled(false)
		val := false
		cfg.MCPEnabled = &val
		if err := config.SaveConfig(configPath, cfg); err != nil {
			chat.PrintError(fmt.Sprintf("❌ Failed to save config: %v", err))
		} else {
			chat.PrintSystem("🔌 MCP Integration: DISABLED (saved to config.json)")
		}
	case "/reset", "/clear":
		engine.ClearHistory()
		chat.PrintSystem("🧹 Conversation history cleared.")
	case "/metrics":
		state := engine.ToggleMetrics()
		if state {
			chat.PrintSystem("📊 Performance metrics: ENABLED")
		} else {
			chat.PrintSystem("📊 Performance metrics: DISABLED")
		}
	case "/servers":
		servers := mcpManager.GetServers()
		if len(servers) == 0 {
			chat.PrintSystem("🔌 No MCP servers connected.")
			return false
		}
		fmt.Println("\033[36m🔌 Connected MCP Servers:\033[0m")
		for _, s := range servers {
			fmt.Printf("  • \033[32;1m%s\033[0m (%s)\n", s.Name, s.Type)
			fmt.Printf("    Location: %s\n", s.Location)
			fmt.Printf("    Tools:    %d registered\n", s.ToolCount)
		}
	case "/prompts":
		prompts := mcpManager.GetPrompts()
		if len(prompts) == 0 {
			chat.PrintSystem("📝 No MCP prompts available.")
			return false
		}
		fmt.Println("\033[36m📝 Available MCP Prompts:\033[0m")
		for _, p := range prompts {
			fmt.Printf("  • \033[32;1m%s\033[0m (from %s)\n", p.Name, p.ServerName)
			if p.Description != "" {
				fmt.Printf("    Description: %s\n", p.Description)
			}
			if len(p.Arguments) > 0 {
				var argNames []string
				for _, arg := range p.Arguments {
					reqStr := ""
					if arg.Required {
						reqStr = "*"
					}
					argNames = append(argNames, fmt.Sprintf("%s%s", arg.Name, reqStr))
				}
				fmt.Printf("    Arguments:   %s (* = required)\n", strings.Join(argNames, ", "))
			}
		}
	case "/prompt":
		if len(parts) < 2 {
			chat.PrintError("❌ Error: Please specify a prompt name. Example: /prompt my-template key=value")
			return false
		}
		promptName := parts[1]

		args := make(map[string]string)
		for _, arg := range parts[2:] {
			kv := strings.SplitN(arg, "=", 2)
			if len(kv) == 2 {
				args[kv[0]] = kv[1]
			}
		}

		chat.PrintSystem(fmt.Sprintf("🔄 Loading prompt '%s'...", promptName))
		result, err := mcpManager.GetPromptByName(ctx, promptName, args)
		if err != nil {
			chat.PrintError(fmt.Sprintf("❌ Error loading prompt: %v", err))
			return false
		}

		var newHistory []openai.ChatCompletionMessage
		newHistory = append(newHistory, openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleSystem,
			Content: engine.GetSystemPrompt(),
		})

		for _, msg := range result.Messages {
			var text string
			switch c := msg.Content.(type) {
			case *sdk.TextContent:
				text = c.Text
			default:
				data, _ := json.Marshal(c)
				text = string(data)
			}
			newHistory = append(newHistory, openai.ChatCompletionMessage{
				Role:    string(msg.Role),
				Content: text,
			})
		}

		engine.SetHistory(newHistory)
		chat.PrintSystem(fmt.Sprintf("✅ Prompt '%s' loaded. Loaded %d messages into context. You can start chatting!", promptName, len(result.Messages)))
	case "/model":
		if len(parts) < 2 {
			chat.PrintError("❌ Error: Please specify a model name. Example: /model llama3.1")
			return false
		}
		newModel := parts[1]
		engine.SetModel(newModel)
		chat.PrintSystem(fmt.Sprintf("🔄 Switched active model to: %s", newModel))
	default:
		chat.PrintError(fmt.Sprintf("❌ Unknown command: %s. Type /help for a list of commands.", cmd))
	}
	return false
}
