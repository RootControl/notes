package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runCLI executes the CLI against a temporary notes directory.
func runCLI(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()

	t.Setenv("NOTES_DIR", dir)
	var out bytes.Buffer
	err := run(args, &out)

	return out.String(), err
}

func TestRunListsEmptyDirectory(t *testing.T) {
	dir := t.TempDir()

	out, err := runCLI(t, dir)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(out, "No notes yet") {
		t.Errorf("output = %q, want an empty-directory message", out)
	}
}

func TestRunListAndSearchAndRemove(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "journal.md"), []byte("buy milk\n"), filePerm); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	out, err := runCLI(t, dir, "list")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(out, "journal.md") {
		t.Errorf("list output = %q, want journal.md", out)
	}

	out, err = runCLI(t, dir, "search", "MILK")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if !strings.Contains(out, "journal.md:1: buy milk") {
		t.Errorf("search output = %q", out)
	}

	out, err = runCLI(t, dir, "cat", "journal")
	if err != nil {
		t.Fatalf("cat: %v", err)
	}
	if out != "buy milk\n" {
		t.Errorf("cat output = %q, want %q", out, "buy milk\n")
	}

	if _, err := runCLI(t, dir, "rm", "journal"); err != nil {
		t.Fatalf("rm: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "journal.md")); !os.IsNotExist(err) {
		t.Errorf("note still present after rm: %v", err)
	}
}

func TestRunHelpAndVersion(t *testing.T) {
	dir := t.TempDir()

	out, err := runCLI(t, dir, "help")
	if err != nil {
		t.Fatalf("help: %v", err)
	}
	if !strings.Contains(out, "Usage:") {
		t.Errorf("help output = %q", out)
	}

	out, err = runCLI(t, dir, "--version")
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if !strings.Contains(out, version) {
		t.Errorf("version output = %q, want %q", out, version)
	}
}

func TestRunRejectsUnknownOptionAndBadArity(t *testing.T) {
	dir := t.TempDir()

	if _, err := runCLI(t, dir, "--bogus"); err == nil {
		t.Error("run(--bogus) succeeded, want an error")
	}
	if _, err := runCLI(t, dir, "a", "b"); err == nil {
		t.Error("run(a b) succeeded, want an error")
	}
	if _, err := runCLI(t, dir, "mv", "only-one"); err == nil {
		t.Error("run(mv only-one) succeeded, want an error")
	}
}

func TestRunPath(t *testing.T) {
	dir := t.TempDir()

	out, err := runCLI(t, dir, "path")
	if err != nil {
		t.Fatalf("path: %v", err)
	}
	if strings.TrimSpace(out) != dir {
		t.Errorf("path output = %q, want %q", out, dir)
	}

	out, err = runCLI(t, dir, "path", "journal")
	if err != nil {
		t.Fatalf("path journal: %v", err)
	}
	if want := filepath.Join(dir, "journal.md"); strings.TrimSpace(out) != want {
		t.Errorf("path output = %q, want %q", out, want)
	}

	if _, err := runCLI(t, dir, "path", "../escaped"); err == nil {
		t.Error("path ../escaped succeeded, want an error")
	}
}

func TestRunOpenUsesEditorAndDiscardsEmptyNotes(t *testing.T) {
	dir := t.TempDir()

	// A stand-in editor that writes to whatever file it is handed.
	script := filepath.Join(t.TempDir(), "fake-editor")
	body := "#!/bin/sh\nprintf 'written by the editor\\n' >> \"$1\"\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	t.Setenv("NOTES_EDITOR", script)

	out, err := runCLI(t, dir, "journal")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !strings.Contains(out, "Created new note") {
		t.Errorf("output = %q, want a creation message", out)
	}
	content, err := os.ReadFile(filepath.Join(dir, "journal.md"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(content) != "written by the editor\n" {
		t.Errorf("content = %q", content)
	}

	// An editor that saves nothing should leave no note behind.
	noop := filepath.Join(t.TempDir(), "noop-editor")
	if err := os.WriteFile(noop, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	t.Setenv("NOTES_EDITOR", noop)

	if _, err := runCLI(t, dir, "scratch"); err != nil {
		t.Fatalf("open scratch: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "scratch.md")); !os.IsNotExist(err) {
		t.Errorf("empty note was kept: %v", err)
	}
}

func TestRunOpenReportsMissingEditor(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NOTES_EDITOR", filepath.Join(t.TempDir(), "does-not-exist"))

	if _, err := runCLI(t, dir, "journal"); err == nil {
		t.Fatal("open with a missing editor succeeded, want an error")
	}
	// The note must not be left behind when the editor never ran.
	if _, err := os.Stat(filepath.Join(dir, "journal.md")); !os.IsNotExist(err) {
		t.Errorf("note kept after editor failure: %v", err)
	}
}
