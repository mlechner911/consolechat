# Minimal LLM Console Chat

A minimal, lightweight, command-line chat interface that connects to **Ollama (openAI)** and supports **Model Context Protocol (MCP)** servers with automatic **tool calling (function calling)**.

**Current Version:** `v1.2.0`  
**License:** MIT (Michael Lechner)

---

## 🚀 Features

- **Minimalist Core**: Built as a pure, zero-overhead console loop (`REPL`) designed to fit into terminal workflows.
- **Polished Command Line UX**: Powered by `readline`, offering persistent history navigation (arrow keys/history file) and clean command-line editing/backspace behavior.
- **Tab Completion**: Supports dynamic command line tab-completion for slash commands, active Ollama models (with `/model `), and active MCP prompts (with `/prompt `).
- **Local & Remote MCP Transports**:
  - **Local (Stdio)**: Run server commands in background subprocesses using stdio pipes.
  - **Remote (SSE)**: Connect to remote MCP servers over HTTP/HTTPS with Server-Sent Events (SSE).
  - **Authenticated SSE**: Optionally passes a bearer authentication token to remote SSE servers.
- **Dynamic Tool Calling**: Seamlessly translates MCP tools into OpenAI-compatible structures, executes requested tools, and channels data back to the LLM.
- **Thinking / Reasoning Output**: Stateful formatting that dynamically parses `<think>` reasoning blocks (with toggle display support using `/thinking` or in `config.json`).
- **Dynamic Context Injection**:
  - **Workspace CWD**: Automatically detects your current working directory and updates the model's system context so filesystem paths are correctly resolved.
  - **Date Details**: Automatically injects standard English date details (`Today is [Date]`) into the system prompt.
  - **Tool Awareness**: Formats and injects all active tools and descriptions into the system prompt, keeping the LLM aware of its tool capabilities.
- **Polished Console Output**: Utilizes clean, dependency-free ANSI colors to separate user inputs, model replies, tool invocations, thinking blocks, and error alerts.
- **Graceful Termination**: Catches interrupt signals (Ctrl+C / SIGTERM) to safely close all connected MCP server sessions and prevent orphan processes.
- **Subprocess Log Isolation**: Stderr streams from local servers are captured into distinct `mcp_<name>.log` files, keeping the chat console clean.

---

## 📂 Architecture

The project is structured according to Go best practices (`cmd` and `internal` layout):

```
├── cmd/
│   └── mcp-chat/
│       └── main.go       # Launcher entry point, flag parsing, signal capture, and REPL loop.
├── internal/
│   ├── config/
│   │   └── config.go     # Configuration structs, JSON loading, and default template generation.
│   ├── mcp/
│   │   └── client.go     # Coordinates local (Stdio) and remote (SSE) MCP transports.
│   ├── chat/
│   │   └── engine.go     # Chat session engine, tool-calling loop, and ANSI printing helpers.
│   └── version/
│       └── version.go    # Centralized application version number.
├── Taskfile.yml          # Dev-automation tasks (build, run, clean, fmt, tidy, test).
├── config.json           # User configuration file (auto-generated if missing).
├── LICENSE               # MIT License (Michael Lechner).
└── README.md             # Developer documentation.
```

---

## 🛠️ Prerequisites

1. **Go**: Version 1.22+ installed (`go version`).
2. **Ollama**: Installed and running locally (or reachable remotely).
3. **Node.js / NPX**: Installed (required for running Node-based MCP servers).
4. **Tool-Capable Model**: An Ollama model with native tool-calling. Recommended: `qwen2.5-coder:14b` or `llama3.1:latest`.

---

## ⚡ Quick Start

### 1. Build the Binary
Compile the binary using the automated `Taskfile` task:
```bash
task build
```
This builds the application and saves the executable to `bin/mcp-chat`.

### 2. Run the Chat
Start the application (this will generate a default `config.json` if it does not exist):
```bash
task run
```

---

## ⚙️ Development Automation (Taskfile)

A `Taskfile.yml` is provided to automate common development steps:

```bash
# Build the binary
task build

# Run with custom model override
task run -- -model llama3.1

# Format all Go source files (uses gofumpt, falls back to go fmt)
task fmt

# Run static analysis check (go vet)
task vet

# Run unit tests
task test

# Clean build artifacts and temporary server logs
task clean
```

---

## 🔧 Configuration (`config.json`)

The application is configured via `config.json`. You can configure local models, remote servers, or command-based servers, and toggle them globally or individually:

```json
{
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
    },
    "my-remote-server": {
      "url": "http://localhost:3001/sse",
      "token": "your-secret-bearer-token",
      "enabled": false
    }
  }
}
```

### Configuration Options:
- **`mcp_enabled`** (boolean, optional): Set to `false` to disable passing MCP tools to the LLM by default on startup. Defaults to `true`.
- **`show_thinking`** (boolean, optional): Set to `false` to hide LLM reasoning/thinking traces by default on startup. Defaults to `true`.
- **`system_prompt`** (string, optional): Base custom system prompt instruction set. Prepended to the automatic workspace CWD and date system context. Defaults to empty.
- **`enabled`** (boolean, optional, per-server): Set to `false` to prevent connecting to or starting a specific MCP server. Defaults to `true`.
- **`token`** (string, optional, per-server): Provide a bearer authorization token for SSE remote servers.

### Server Configuration Types:
1. **Local Server (command)**: Uses `command`, `args`, and optional environment variables `env`. Starts as a subprocess.
2. **Remote Server (url)**: Uses `url` to hook into a Server-Sent Events (SSE) server over HTTP/HTTPS. Optionally accepts a `token` for bearer authentication.

## 💬 Interactive Slash Commands

> [!NOTE]
> The command line supports persistent input history (via the `.chat_history` file, accessible via UP/DOWN arrow keys) and **Tab Completion** for slash commands, available Ollama models (with `/model `), and active MCP prompts (with `/prompt `).

Inside the chat session, you can execute the following commands directly in the prompt line:

- `/help`: Lists all available commands.
- `/model <name>`: Switch the active Ollama model dynamically (e.g., `/model llama3.2:3b`).
- `/metrics`: Toggle displaying generation time, prompt tokens, completion tokens, and speed (tokens/sec).
- `/servers`: List all connected local and remote MCP servers and their tool counts.
- `/prompts`: List all available MCP prompts exposed by connected servers.
- `/prompt <name> [arg=val]`: Load a prompt template context with arguments as system messages.
- `/system [text]`: View current system prompt, or dynamically update the custom system prompt and persist it back to `config.json`.
- `/thinking`: Toggle display of thinking/reasoning blocks dynamically and persist the preference.
- `/enablemcp`: Enable MCP tools integration dynamically.
- `/disablemcp`: Disable MCP tools integration dynamically (hides tools from LLM).
- `/reset` or `/clear`: Clear conversation history and reset context.
- `/exit` or `/quit`: Safely disconnect from all MCP servers and exit the application.

---

## ⚖️ License

Distributed under the MIT License. See [LICENSE](file:///Users/mlc/mlconsolechat/LICENSE) for more information.

Copyright (c) 2026 Michael Lechner
