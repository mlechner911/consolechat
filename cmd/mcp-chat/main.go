package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/chzyer/readline"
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

	// Set up autocomplete prefix tree
	completer := readline.NewPrefixCompleter(
		readline.PcItem("/model", readline.PcItemDynamic(func(line string) []string {
			models, err := engine.ListModels(context.Background())
			if err != nil {
				return nil
			}
			return models
		})),
		readline.PcItem("/metrics"),
		readline.PcItem("/servers"),
		readline.PcItem("/prompts"),
		readline.PcItem("/prompt", readline.PcItemDynamic(func(line string) []string {
			prompts := mcpManager.GetPrompts()
			names := make([]string, 0, len(prompts))
			for _, p := range prompts {
				names = append(names, p.Name)
			}
			return names
		})),
		readline.PcItem("/system"),
		readline.PcItem("/thinking"),
		readline.PcItem("/enablemcp"),
		readline.PcItem("/disablemcp"),
		readline.PcItem("/reset"),
		readline.PcItem("/clear"),
		readline.PcItem("/help"),
		readline.PcItem("/exit"),
		readline.PcItem("/quit"),
	)

	// 6. Interactive Chat Loop (using readline for proper backspace, arrow keys, and history/tab-completion support)
	rl, err := readline.NewEx(&readline.Config{
		Prompt:          "\033[32;1m👤 You: \033[0m",
		HistoryFile:     ".chat_history",
		AutoComplete:    completer,
		InterruptPrompt: "^C",
		EOFPrompt:       "exit",
	})
	if err != nil {
		chat.PrintError(fmt.Sprintf("Failed to initialize terminal interface: %v", err))
		os.Exit(1)
	}
	defer rl.Close()

	for {
		input, err := rl.Readline()
		if err != nil {
			if err == readline.ErrInterrupt {
				// clear line on Ctrl+C interrupt
				continue
			}
			if err == io.EOF {
				fmt.Println("👋 Goodbye!")
				break
			}
			chat.PrintError(fmt.Sprintf("Read error: %v", err))
			break
		}

		input = strings.TrimSpace(input)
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

