package chat

import (
	"fmt"
)

// PrintUser prints the user's label or prefix to the console in bold green.
func PrintUser(msg string) {
	fmt.Printf("\033[32;1m%s\033[0m", msg)
}

// PrintAssistant prints the assistant's label or prefix to the console in bold blue.
func PrintAssistant(msg string) {
	fmt.Printf("\033[34;1m%s\033[0m", msg)
}

// PrintSystem prints a system notice to the console in cyan.
func PrintSystem(msg string) {
	fmt.Printf("\033[36m%s\033[0m\n", msg)
}

// PrintError prints an error message to the console in bold red.
func PrintError(msg string) {
	fmt.Printf("\033[31;1m%s\033[0m\n", msg)
}

// PrintThinking prints the model's thinking block to the console in dark gray.
func PrintThinking(msg string) {
	fmt.Printf("\033[90m%s\033[0m\n", msg)
}
