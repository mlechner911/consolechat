# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.2.1] - 2026-06-23

### Fixed
- Intercepted and mapped Ollama's proprietary streaming field `reasoning` to `reasoning_content` to fix missing reasoning blocks when using standard OpenAI Go client wrappers with DeepSeek R1 and other thinking models.

## [1.2.0] - 2026-06-23

### Added
- Integrated `chzyer/readline` for proper terminal history, editing, and arrow-key cursor support.
- Implemented dynamic tab-completion for slash commands, Ollama models, and MCP prompts.
- Added authenticated remote SSE transport with custom bearer tokens.
- Structured stateful `<think>` reasoning block handling and toggle functionality.
- Configured dynamic context injection (Workspace directory and current date).
- Switched default Ollama model to `qwen3.5`.
- Formatted codebase using `gofumpt` and set up static analysis via `go vet`.

## [1.1.0] - 2026-06-23

### Added
- Implemented core REPL loop interface.
- Added local Stdio and remote SSE MCP transport modes.
- Configured dynamic tool calling pipeline and subprocess stderr redirection.
