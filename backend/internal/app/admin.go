package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"todolist/internal/auth"
	"todolist/internal/config"
)

// AdminUsage lists the administration subcommands.
const AdminUsage = `commands:
  reset-password <username>   set a new password for the user (read from stdin) and end all of their sessions`

// RunAdmin runs an administration subcommand against the configured database.
// The new password is read from the first line of stdin, never from the
// command line, so it stays out of shell history and process listings.
func RunAdmin(ctx context.Context, cfg config.Config, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 || args[0] != "reset-password" {
		return fmt.Errorf("unknown command\n%s", AdminUsage)
	}
	if len(args) != 2 {
		return fmt.Errorf("usage: reset-password <username>\n%s", AdminUsage)
	}
	username := args[1]
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read the new password from stdin: %w", err)
	}
	password := trimLineEnd(line)

	a, err := New(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		return err
	}
	defer a.Close()
	switch err := a.auth.ResetPassword(ctx, username, password); {
	case errors.Is(err, auth.ErrUserNotFound):
		return fmt.Errorf("user %q does not exist", username)
	case err != nil:
		var pe *auth.PolicyError
		if errors.As(err, &pe) {
			return fmt.Errorf("new password rejected: %s", pe.Message)
		}
		return err
	}
	_, err = fmt.Fprintf(stdout, "password of %q was reset; all of their sessions have been ended\n", username)
	return err
}

func trimLineEnd(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
