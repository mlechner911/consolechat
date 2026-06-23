package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sashabaranov/go-openai"
	"mlconsolechat/internal/chat"
	"mlconsolechat/internal/config"
	"mlconsolechat/internal/mcp"
	"mlconsolechat/internal/version"
)

func main() {
	// 1. Parse CLI flags
	configPath := flag.String("config", "config.json", "Path to the JSON configuration file")
	flagModel := flag.String("model", "", "Ollama model name (overrides config)")
	flagHost := flag.String("host", "", "Ollama host server address (overrides config)")
	flag.Parse()

	fmt.Println("\033[36;1m=========================================================\033[0m")
	fmt.Printf("\033[36;1m🤖 Go-MCP LLM CLI Chat Launcher v%s\033[0m\n", version.Version)
	fmt.Println("\033[36m   MIT License - Copyright (c) 2026 Michael Lechner\033[0m")
	fmt.Println("\033[36;1m=========================================================\033[0m")

	// 2. Load configuration
	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		chat.PrintError(fmt.Sprintf("Failed to load config: %v", err))
		os.Exit(1)
	}

	// 3. Resolve final model and host settings
	host := cfg.Ollama.Host
	if *flagHost != "" {
		host = *flagHost
	}

	model := cfg.Ollama.Model
	if *flagModel != "" {
		model = *flagModel
	}

	chat.PrintSystem(fmt.Sprintf("📍 Ollama Server: %s", host))
	chat.PrintSystem(fmt.Sprintf("🏷️  Active Model:  %s", model))

	// Create root execution context
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 4. Initialize MCP Manager
	mcpManager := mcp.NewMCPManager()

	// Setup OS interrupt signal handling to ensure clean exit of subprocesses
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		fmt.Println("\n👋 Shutting down MCP servers and exiting...")
		mcpManager.Close()
		cancel()
		os.Exit(0)
	}()

	// Connect to configured MCP servers
	if len(cfg.MCPServers) > 0 {
		if err := mcpManager.Initialize(ctx, cfg.MCPServers); err != nil {
			chat.PrintError(fmt.Sprintf("Failed to initialize MCP servers: %v", err))
			mcpManager.Close()
			os.Exit(1)
		}
	} else {
		chat.PrintSystem("⚠️  No MCP servers configured. Running in chat-only mode without tools.")
	}
	defer mcpManager.Close()

	// 5. Initialize Chat Engine
	engine := chat.NewChatEngine(host, model, mcpManager, cfg.ShowMetrics, cfg.IsMCPEnabled(), cfg.SystemPrompt, cfg.IsShowThinking())

	fmt.Println("\n💬 Chat interface ready! Type your prompt below.")
	fmt.Println("   Type '/help' for a list of commands, or '/exit' to quit.")
	fmt.Println()

	// 6. Interactive Chat Loop
	scanner := bufio.NewScanner(os.Stdin)
	for {
		chat.PrintUser("👤 You: ")
		if !scanner.Scan() {
			break
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		// Intercept and handle slash commands
		if strings.HasPrefix(input, "/") {
			shouldExit := handleSlashCommand(ctx, input, engine, mcpManager, cfg, *configPath)
			if shouldExit {
				break
			}
			continue
		}

		// Legacy exit handling in case user forgets slash prefix
		if strings.ToLower(input) == "exit" || strings.ToLower(input) == "quit" {
			fmt.Println("👋 Goodbye!")
			break
		}

		// Send message and execute the tool calling workflow
		if err := engine.SendMessage(ctx, input); err != nil {
			chat.PrintError(fmt.Sprintf("❌ Error: %v", err))
		}
		fmt.Println() // Spacer newline
	}
}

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
