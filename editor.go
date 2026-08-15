package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// editorEnvVars are consulted in order before falling back to editorFallbacks.
var editorEnvVars = []string{"NOTES_EDITOR", "VISUAL", "EDITOR"}

// editorFallbacks are tried, in order, when no editor is configured.
var editorFallbacks = []string{"nvim", "vim", "nano", "vi", "notepad"}

// errNoEditor is returned when no usable editor could be found.
var errNoEditor = errors.New("no editor found: set $EDITOR (or $NOTES_EDITOR) to your preferred editor")

// editorCommand returns the editor command and any leading arguments, honouring
// $NOTES_EDITOR, $VISUAL and $EDITOR before falling back to common editors on
// $PATH.
func editorCommand() ([]string, error) {
	for _, key := range editorEnvVars {
		value := strings.TrimSpace(os.Getenv(key))
		if value == "" {
			continue
		}
		// Editors are commonly configured with flags, e.g. "code --wait".
		fields := strings.Fields(value)
		if _, err := exec.LookPath(fields[0]); err != nil {
			return nil, fmt.Errorf("editor %q from $%s is not executable: %w", fields[0], key, err)
		}
		return fields, nil
	}

	for _, candidate := range editorFallbacks {
		if _, err := exec.LookPath(candidate); err == nil {
			return []string{candidate}, nil
		}
	}

	return nil, errNoEditor
}

// edit opens path in the user's editor, wiring it to the current terminal.
func edit(path string) error {
	command, err := editorCommand()
	if err != nil {
		return err
	}

	args := append(append([]string{}, command[1:]...), path)
	cmd := exec.Command(command[0], args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("%s exited with status %d", command[0], exitErr.ExitCode())
		}
		return fmt.Errorf("running %s: %w", command[0], err)
	}

	return nil
}
