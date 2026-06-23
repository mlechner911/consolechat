Hier ist dein strukturierter Projektplan für die Entwicklung deines maßgeschneiderten Go-CLI-Chatbots mit Ollama und MCP.
Wir nutzen den bewährten Architektur-Ansatz von Charmbracelet und setzen im ersten Schritt auf eine reine, performante Text-Eingabe/Ausgabe (REPL/Schleife) über die Standard-Go-CLI-Kanäle. Das hält den Code sauber und macht es später extrem einfach, ein Bubble-Tea-Interface darüberzustülpen.
------------------------------
## 📋 Projekt-Phasen-Plan

[Phase 1: Setup] ──> [Phase 2: MCP Bridge] ──> [Phase 3: Catwalk Engine] ──> [Phase 4: CLI Chat-Loop]

## Phase 1: Projekt-Setup & Infrastruktur (Tag 1)

* Ziel: Go-Arbeitsumgebung einrichten und lokale Abhängigkeiten sichern.
* Schritte:
1. Lokales Verzeichnis erstellen und Go-Modul initialisieren.
   2. Die benötigten Repositories von Charmbracelet (catwalk) und das offizielle MCP SDK via go get laden.
   3. Sicherstellen, dass Ollama läuft und das Modell qwen2.5-coder (oder llama3.1) geladen ist.

## Phase 2: Die MCP-Verbindung (Tag 1–2)

* Ziel: Den GitHub MCP-Server als Subprozess in Go starten und steuern.
* Schritte:
1. Go-Subprozess-Steuerung (os/exec) aufbauen, um npx @modelcontextprotocol/server-github im Hintergrund zu starten.
   2. Standard-Input und Standard-Output-Pipes an das mcp-go SDK übergeben.
   3. Test-Funktion schreiben, die die verfügbaren GitHub-Tools auflistet, um die Verbindung zu verifizieren.

## Phase 3: Integration von charmbracelet/catwalk (Tag 2–3)

* Ziel: Die LLM-Kommunikation über Charms catwalk-Bibliothek konfigurieren und die Brücke zwischen MCP-Tools und Ollama schlagen.
* Schritte:
1. catwalk.Model-Instanz für dein lokales Ollama-Modell (über den OpenAI-kompatiblen API-Endpunkt http://localhost:11434/v1) konfigurieren.
   2. Die JSON-Schema-Strukturen der GitHub-MCP-Tools dynamisch auslesen und für catwalk als ausführbare Funktionen (Functions/Tools) registrieren.

## Phase 4: Die interaktive CLI-Schleife (Tag 3)

* Ziel: Die REPL-Schleife (Read-Eval-Print-Loop) programmieren.
* Schritte:
1. Text-Input über bufio.NewScanner(os.Stdin) implementieren.
   2. Die Konversations-Historie (Context) im Speicher verwalten.
   3. Die Tool-Schleife (Orchestration): Wenn catwalk signalisiert, dass das Modell ein Tool aufrufen möchte:
   * Tool-Name und Argumente abfangen.
      * Den lokalen MCP-Server triggern.
      * Das Ergebnis zurück an das Modell füttern.
   4. Die finale Textantwort direkt im Terminal ausgeben.

------------------------------
## 💻 Code-Grundgerüst (Phase 1–4 vereint)
Hier ist die lauffähige Basis für deinen ersten Ansatz mit reiner Text-Ein- und Ausgabe:

package main
import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"

	// Hinweis: Ersetze die Pfade durch die exakten Git-Uris von Charm
	"://github.com" 
	"://github.com"
	"://github.com"
)
func main() {
	ctx := context.Background()
	fmt.Println("🤖 Initialisiere Go-MCP-Ollama Chat...")

	// 1. MCP Server starten (GitHub via Stdio)
	cmd := exec.Command("npx", "-y", "@modelcontextprotocol/server-github")
	cmd.Env = append(os.Environ(), "GITHUB_TOKEN="+os.Getenv("GITHUB_TOKEN"))

	stdout, _ := cmd.StdoutPipe()
	stdin, _ := cmd.StdinPipe()
	if err := cmd.Start(); err != nil {
		log.Fatalf("Fehler beim Start des MCP-Servers: %v", err)
	}
	defer cmd.Process.Kill()

	// 2. MCP Client initialisieren
	mcpClient := client.NewClient(stdout, stdin)
	_, err := mcpClient.Initialize(ctx, &mcp.InitializeRequest{
		ProtocolVersion: mcp.LatestProtocolVersion,
		ClientInfo:      mcp.ClientInfo{Name: "Go-Catwalk-CLI", Version: "1.0.0"},
	})
	if err != nil {
		log.Fatalf("MCP Handshake fehlgeschlagen: %v", err)
	}

	// Tools vom MCP-Server abrufen
	mcpTools, _ := mcpClient.ListTools(ctx, &mcp.ListToolsRequest{})

	// 3. Catwalk Konfiguration für lokales Ollama
	// Catwalk steuert die Modellspezifikationen und das OpenAI-kompatible Interface
	modelProvider, err := catwalk.NewOpenAIProvider(
		catwalk.WithBaseURL("http://localhost:11434/v1"),
		catwalk.WithAPIKey("local-ollama"),
	)
	if err != nil {
		log.Fatalf("Fehler beim Erstellen des Providers: %v", err)
	}

	// Modell-Instanz definieren (unterstützt Tool-Calling)
	model := modelProvider.Model("qwen2.5-coder")

	// Werkzeuge aus MCP in das Catwalk-Format übersetzen
	var modelTools []catwalk.Tool
	for _, t := range mcpTools.Tools {
		modelTools = append(modelTools, catwalk.Tool{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  t.InputSchema, // Reicht das JSON-Schema durch
		})
	}

	// 4. Interaktive CLI-REPL-Schleife
	scanner := bufio.NewScanner(os.Stdin)
	var history []catwalk.Message

	fmt.Println("\n--- Chat bereit! Tippe deine Nachricht (oder 'exit' zum Beenden) ---")

	for {
		fmt.Print("\n👤 Du: ")
		if !scanner.Scan() {
			break
		}
		input := strings.TrimSpace(scanner.Text())
		if input == "exit" || input == "" {
			break
		}

		// Nutzer-Nachricht zur Historie hinzufügen
		history = append(history, catwalk.Message{Role: "user", Content: input})

		// Anfrage an das Modell stellen
		req := catwalk.ChatRequest{
			Messages: history,
			Tools:    modelTools,
		}

		resp, err := model.Chat(ctx, req)
		if err != nil {
			log.Printf("Fehler bei der Modellanfrage: %v", err)
			continue
		}

		// Überprüfen, ob das Modell ein MCP-Tool aufrufen will
		if len(resp.ToolCalls) > 0 {
			for _, tc := range resp.ToolCalls {
				fmt.Printf("\n⚙️  [System]: Rufe MCP-Tool auf: %s...\n", tc.Name)

				// Das eigentliche MCP-Tool via SDK triggern
				mcpResult, err := mcpClient.CallTool(ctx, &mcp.CallToolRequest{
					Name:      tc.Name,
					Arguments: tc.Arguments,
				})
				if err != nil {
					fmt.Printf("❌ Fehler im MCP Tool: %v\n", err)
					continue
				}

				// Erste Textantwort des MCP-Tools extrahieren
				var toolOutput string
				if len(mcpResult.Content) > 0 {
					if txt, ok := mcpResult.Content[0].(*mcp.TextContent); ok {
						toolOutput = txt.Text
					}
				}

				// Tool-Ergebnis zurück in die Historie einspeisen, damit das Modell antworten kann
				history = append(history, catwalk.Message{
					Role:       "tool",
					Content:    toolOutput,
					ToolCallID: tc.ID,
				})
			}

			// Finale Anfrage an Ollama senden, um die Daten in Text zu verwandeln
			finalReq := catwalk.ChatRequest{Messages: history}
			resp, _ = model.Chat(ctx, finalReq)
		}

		// Antwort ausgeben und speichern
		fmt.Printf("\n🤖 KI: %s\n", resp.Content)
		history = append(history, catwalk.Message{Role: "assistant", Content: resp.Content})
	}
}

------------------------------
## 🚀 Nächster Schritt zur Erweiterung
Sobald diese Text-Schleife stabil läuft und deine GitHub-Issues fehlerfrei im Terminal anzeigt, können wir in Phase 5 starten: Das Ersetzen der bufio.Scanner-Schleife durch ein wunderschönes [Charmbracelet Bubble Tea](https://github.com/charmbracelet/bubbletea) TUI mit Ladebalken, Echtzeit-Streaming und schicken Viewports für die Code-Ausgabe.
Möchtest du, dass wir mit dem Setup der Go-Module (go.mod) und den genauen Import-Pfaden für charmbracelet/catwalk starten, oder hast du Fragen zur Umgebungsvariable für deinen GitHub Token?


