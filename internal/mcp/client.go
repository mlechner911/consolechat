package mcp

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"mlconsolechat/internal/config"
	"mlconsolechat/internal/version"
)

// ServerInfo holds status and metadata for a connected MCP server.
type ServerInfo struct {
	Name      string
	Type      string // "Local (Stdio)" or "Remote (SSE)"
	Location  string // Command/args or URL
	ToolCount int
}

// PromptInfo holds metadata for an available MCP prompt template.
type PromptInfo struct {
	ServerName  string
	Name        string
	Description string
	Arguments   []*mcp.PromptArgument
}

// MCPManager coordinates connections to one or more MCP servers.
type MCPManager struct {
	sessions  []*mcp.ClientSession
	tools     []*mcp.Tool
	toolMap   map[string]*mcp.ClientSession
	serverMap map[string]*mcp.ClientSession
	logFiles  []*os.File
	servers   []ServerInfo
	prompts   []PromptInfo
}

// NewMCPManager initializes an empty MCP manager.
func NewMCPManager() *MCPManager {
	return &MCPManager{
		sessions:  make([]*mcp.ClientSession, 0),
		tools:     make([]*mcp.Tool, 0),
		toolMap:   make(map[string]*mcp.ClientSession),
		serverMap: make(map[string]*mcp.ClientSession),
		logFiles:  make([]*os.File, 0),
		servers:   make([]ServerInfo, 0),
		prompts:   make([]PromptInfo, 0),
	}
}

// Initialize spawns and connects to each MCP server specified in the configurations.
func (m *MCPManager) Initialize(ctx context.Context, serverConfigs map[string]config.ServerConfig) error {
	for name, sCfg := range serverConfigs {
		if !sCfg.IsEnabled() {
			fmt.Printf("🔌 MCP Server '%s' is disabled in configuration. Skipping...\n", name)
			continue
		}

		var transport mcp.Transport
		var logInfo string

		if sCfg.URL != "" {
			fmt.Printf("🔌 Connecting to Remote MCP Server (SSE): %s at %s...\n", name, sCfg.URL)
			var httpClient *http.Client
			if sCfg.Token != "" {
				httpClient = &http.Client{
					Transport: &authRoundTripper{
						token: sCfg.Token,
						next:  http.DefaultTransport,
					},
				}
				logInfo = fmt.Sprintf("SSE url: %s (Authenticated)", sCfg.URL)
			} else {
				logInfo = fmt.Sprintf("SSE url: %s", sCfg.URL)
			}

			transport = &mcp.SSEClientTransport{
				Endpoint:   sCfg.URL,
				HTTPClient: httpClient,
			}
		} else if sCfg.Command != "" {
			fmt.Printf("🔌 Connecting to Local MCP Server (Stdio): %s...\n", name)

			// Set up subprocess Command with cancellation context
			cmd := exec.CommandContext(ctx, sCfg.Command, sCfg.Args...)
			
			// Inherit the host OS environment, and inject custom server environment variables
			cmd.Env = os.Environ()
			for k, v := range sCfg.Env {
				cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, v))
			}

			// Create a log file for stderr redirect to avoid polluting the terminal
			logFileName := fmt.Sprintf("mcp_%s.log", name)
			logFile, err := os.OpenFile(logFileName, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
			if err == nil {
				cmd.Stderr = logFile
				m.logFiles = append(m.logFiles, logFile)
			} else {
				// fallback to discarding if log file creation fails
				cmd.Stderr = os.NewFile(0, os.DevNull)
			}

			transport = &mcp.CommandTransport{
				Command: cmd,
			}
			logInfo = fmt.Sprintf("logs redirected to %s", logFileName)
		} else {
			continue
		}

		client := mcp.NewClient(&mcp.Implementation{
			Name:    "go-mcp-chat-client",
			Version: version.Version,
		}, nil)

		session, err := client.Connect(ctx, transport, nil)
		if err != nil {
			return fmt.Errorf("failed to start or connect to MCP server '%s': %w (%s)", name, err, logInfo)
		}

		m.sessions = append(m.sessions, session)
		m.serverMap[name] = session

		info := ServerInfo{
			Name: name,
		}
		if sCfg.URL != "" {
			info.Type = "Remote (SSE)"
			info.Location = sCfg.URL
		} else {
			info.Type = "Local (Stdio)"
			info.Location = sCfg.Command
		}

		// List tools exposed by this server
		toolsResult, err := session.ListTools(ctx, nil)
		if err != nil {
			session.Close()
			return fmt.Errorf("failed to list tools for server '%s': %w", name, err)
		}

		fmt.Printf("✅ Connected to %s. Registered %d tools (%s).\n", name, len(toolsResult.Tools), logInfo)
		for _, tool := range toolsResult.Tools {
			m.tools = append(m.tools, tool)
			m.toolMap[tool.Name] = session
			fmt.Printf("   - %s: %s\n", tool.Name, tool.Description)
		}

		info.ToolCount = len(toolsResult.Tools)
		m.servers = append(m.servers, info)

		// List prompts exposed by this server (optional capability)
		promptsResult, err := session.ListPrompts(ctx, nil)
		if err == nil && promptsResult != nil {
			for _, p := range promptsResult.Prompts {
				m.prompts = append(m.prompts, PromptInfo{
					ServerName:  name,
					Name:        p.Name,
					Description: p.Description,
					Arguments:   p.Arguments,
				})
			}
		}
	}
	return nil
}

// Close gracefully terminates all MCP sessions and closes redirect log files.
func (m *MCPManager) Close() {
	for _, session := range m.sessions {
		session.Close()
	}
	for _, file := range m.logFiles {
		file.Close()
	}
}

// GetTools returns the list of all registered tools from all MCP servers.
func (m *MCPManager) GetTools() []*mcp.Tool {
	return m.tools
}

// GetServers returns status and metadata for all connected MCP servers.
func (m *MCPManager) GetServers() []ServerInfo {
	return m.servers
}

// GetPrompts returns all prompts discovered from connected MCP servers.
func (m *MCPManager) GetPrompts() []PromptInfo {
	return m.prompts
}

// GetPrompt retrieves a specific prompt from a server by name, passing arguments.
func (m *MCPManager) GetPrompt(ctx context.Context, serverName, promptName string, args map[string]string) (*mcp.GetPromptResult, error) {
	session, exists := m.serverMap[serverName]
	if !exists {
		return nil, fmt.Errorf("server '%s' is not connected", serverName)
	}

	params := &mcp.GetPromptParams{
		Name:      promptName,
		Arguments: args,
	}

	return session.GetPrompt(ctx, params)
}

// GetPromptByName retrieves a prompt from the first server that exposes it.
func (m *MCPManager) GetPromptByName(ctx context.Context, name string, args map[string]string) (*mcp.GetPromptResult, error) {
	for _, p := range m.prompts {
		if p.Name == name {
			return m.GetPrompt(ctx, p.ServerName, name, args)
		}
	}
	return nil, fmt.Errorf("prompt '%s' not found on any connected server", name)
}

// CallTool invokes an MCP tool by name with arguments.
func (m *MCPManager) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.CallToolResult, error) {
	session, exists := m.toolMap[name]
	if !exists {
		return nil, fmt.Errorf("tool '%s' is not registered", name)
	}

	params := &mcp.CallToolParams{
		Name:      name,
		Arguments: args,
	}

	return session.CallTool(ctx, params)
}

// authRoundTripper wraps an HTTP RoundTripper and dynamically adds a Bearer Authorization header to requests.
type authRoundTripper struct {
	token string
	next  http.RoundTripper
}

// RoundTrip executes a single HTTP request, injecting the Bearer Authorization header.
func (rt *authRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("Authorization", "Bearer "+rt.token)
	return rt.next.RoundTrip(req)
}
