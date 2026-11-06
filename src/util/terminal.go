package util

import (
	"fmt"
	"os"

	"github.com/rs/zerolog/log"
	"golang.org/x/term"
)

type projectNamer interface{ GetProjectName() (string, error) }

func SetProjectNameAsTerminalTitle(n projectNamer) {
	name, err := n.GetProjectName()
	if err != nil {
		log.Err(err).Msgf("Failed to set terminal title: %v", err)
		return
	}

	SetTerminalTitle(name)
}

// SetTerminalTitle sets the terminal window title. It writes nothing when
// stdout is not a terminal, so piped or redirected output stays clean.
func SetTerminalTitle(title string) {
	// Read os.Stdout at call time: MCP stdio mode and quiet() reassign it.
	out := os.Stdout
	if !term.IsTerminal(int(out.Fd())) {
		return
	}
	fmt.Fprintf(out, "\033]0;process-compose: %s\007", title)
}
