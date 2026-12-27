package commands

import (
	"context"
	"errors"

	"go.laravel.com/console"

	"app/services"
)

// SandboxRestart starts a new sandbox container. The schedule runs it every
// day, so leftover files and processes do not build up (LEN-021).
type SandboxRestart struct{}

func (*SandboxRestart) Name() string        { return "sandbox:restart" }
func (*SandboxRestart) Description() string { return "Start a new code sandbox container" }

func (*SandboxRestart) Run(ctx context.Context, c *console.Console) error {
	sb, ok := services.From(ctx).Sandbox.(interface{ Restart(context.Context) error })
	if !ok {
		return errors.New("the sandbox cannot restart")
	}
	if err := sb.Restart(ctx); err != nil {
		return err
	}
	c.Line("The sandbox container is new.")
	return nil
}
