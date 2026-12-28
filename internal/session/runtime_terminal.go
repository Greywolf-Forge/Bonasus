//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/platform"
	"errors"

	"bonasusx5/internal/gamecore"
)

type RuntimeTerminals struct {
	Python gamecore.TerminalState
	SDK    gamecore.TerminalState
}

func WithPythonRuntimeTerminal(p gamecore.Provider, run func() (gamecore.TerminalState, error)) error {
	client := activeClient.Load()
	if client == nil || client.host == nil || client.provider != p ||
		client.host.tid != platform.ThreadID() || !client.host.opened || client.host.closed {
		return errors.New("Python terminal outside the current session owner")
	}
	host := client.host
	if host.pythonLifetime.active {

		return errors.New("Python terminal recorder is already active")
	}
	host.pythonLifetime.active = true
	host.runtimeTerminals.Python = gamecore.TerminalUnknown
	published := false
	defer func() {
		host.pythonLifetime.active = false
		if !published {

			host.runtimeTerminals.Python = gamecore.TerminalUnknown
			host.pythonLifetime.unresolved = true
		}
	}()
	if run == nil {
		return errors.New("missing Python runtime operation")
	}
	terminal, err := run()

	if activeClient.Load() != client || client.host != host || client.provider != p ||
		host.tid != platform.ThreadID() || !host.opened || host.closed {
		return errors.Join(err, errors.New("Python terminal lost its session owner"))
	}
	switch terminal {
	case gamecore.TerminalUnknown, gamecore.TerminalNotStarted, gamecore.TerminalComplete:
		host.runtimeTerminals.Python = terminal
		if terminal == gamecore.TerminalUnknown {
			host.pythonLifetime.unresolved = true
		}
		published = true
		return err
	default:
		return errors.Join(err, errors.New("invalid Python terminal fact"))
	}
}
