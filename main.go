package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"
)

const version = "0.2.0"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "notes:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	// Handled before touching the filesystem so help always works.
	if len(args) > 0 {
		switch args[0] {
		case "help", "-h", "--help":
			printUsage(out)
			return nil
		case "version", "-v", "--version":
			fmt.Fprintln(out, "notes", version)
			return nil
		}
	}

	store, err := NewStore("")
	if err != nil {
		return err
	}

	if len(args) == 0 {
		return cmdList(store, out, nil)
	}

	command, rest := args[0], args[1:]
	switch command {
	case "list", "ls":
		return cmdList(store, out, rest)
	case "open", "new", "edit":
		return cmdOpen(store, out, rest)
	case "cat", "show":
		return cmdCat(store, out, rest)
	case "rm", "delete":
		return cmdRemove(store, out, rest)
	case "mv", "rename":
		return cmdRename(store, out, rest)
	case "search", "grep":
		return cmdSearch(store, out, rest)
	case "path", "where":
		return cmdPath(store, out, rest)
	default:
		if strings.HasPrefix(command, "-") {
			return fmt.Errorf("unknown option %q (run \"notes help\")", command)
		}
		// Bare "notes <name>" opens a note, as it always has.
		return cmdOpen(store, out, args)
	}
}

func cmdList(store *Store, out io.Writer, args []string) error {
	var filter string
	switch len(args) {
	case 0:
	case 1:
		filter = args[0]
	default:
		return errors.New("usage: notes list [filter]")
	}

	notes, err := store.List(filter)
	if err != nil {
		return err
	}

	if len(notes) == 0 {
		if filter != "" {
			fmt.Fprintf(out, "No notes matching %q in %s\n", filter, store.Dir)
		} else {
			fmt.Fprintf(out, "No notes yet in %s — create one with \"notes <name>\"\n", store.Dir)
		}
		return nil
	}

	writer := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, note := range notes {
		fmt.Fprintf(writer, "%s\t%s\t%s\n", note.Name, formatSize(note.Size), formatAge(note.ModTime))
	}

	return writer.Flush()
}

func cmdOpen(store *Store, out io.Writer, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: notes open <name>")
	}

	path, err := store.Resolve(args[0])
	if err != nil {
		return err
	}

	created, err := store.Create(path)
	if err != nil {
		return err
	}
	if created {
		fmt.Fprintln(out, "Created new note:", store.name(path))
	}

	if err := edit(path); err != nil {
		// A brand new note the editor never wrote to is just clutter.
		if created {
			if empty, statErr := store.IsEmpty(path); statErr == nil && empty {
				os.Remove(path)
			}
		}
		return err
	}

	// The user may have quit without saving anything.
	if created {
		if empty, err := store.IsEmpty(path); err == nil && empty {
			if err := os.Remove(path); err == nil {
				fmt.Fprintln(out, "Discarded empty note:", store.name(path))
			}
		}
	}

	return nil
}

func cmdCat(store *Store, out io.Writer, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: notes cat <name>")
	}

	path, err := store.Resolve(args[0])
	if err != nil {
		return err
	}

	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %s", ErrNotFound, store.name(path))
		}
		return fmt.Errorf("reading note: %w", err)
	}

	if _, err := out.Write(content); err != nil {
		return err
	}
	if len(content) > 0 && !strings.HasSuffix(string(content), "\n") {
		fmt.Fprintln(out)
	}

	return nil
}

func cmdRemove(store *Store, out io.Writer, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: notes rm <name>...")
	}

	for _, name := range args {
		if err := store.Remove(name); err != nil {
			return err
		}
		fmt.Fprintln(out, "Deleted note:", name)
	}

	return nil
}

func cmdRename(store *Store, out io.Writer, args []string) error {
	if len(args) != 2 {
		return errors.New("usage: notes mv <old> <new>")
	}

	newName, err := store.Rename(args[0], args[1])
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Renamed %s -> %s\n", args[0], newName)

	return nil
}

func cmdSearch(store *Store, out io.Writer, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: notes search <query>")
	}

	matches, err := store.Search(args[0])
	if err != nil {
		return err
	}
	if len(matches) == 0 {
		fmt.Fprintf(out, "No matches for %q\n", args[0])
		return nil
	}

	for _, match := range matches {
		fmt.Fprintf(out, "%s:%d: %s\n", match.Note, match.Line, match.Text)
	}

	return nil
}

func cmdPath(store *Store, out io.Writer, args []string) error {
	switch len(args) {
	case 0:
		fmt.Fprintln(out, store.Dir)
		return nil
	case 1:
		path, err := store.Resolve(args[0])
		if err != nil {
			return err
		}
		fmt.Fprintln(out, path)
		return nil
	default:
		return errors.New("usage: notes path [name]")
	}
}

func printUsage(out io.Writer) {
	fmt.Fprint(out, `notes — manage markdown notes from your terminal

Usage:
  notes                     List all notes, newest first
  notes <name>              Create or open a note
  notes list [filter]       List notes, optionally filtered by name
  notes open <name>         Create or open a note (use for names like "list")
  notes cat <name>          Print a note to stdout
  notes search <query>      Search note contents, case-insensitively
  notes mv <old> <new>      Rename a note
  notes rm <name>...        Delete one or more notes
  notes path [name]         Print the notes directory, or a note's full path
  notes help                Show this help
  notes version             Show the version

Names without an extension get `+"`.md`"+`. Subdirectories work: "notes work/todo".

Environment:
  NOTES_DIR     Notes directory (default: ~/`+dirName+`)
  NOTES_EDITOR  Editor to use; otherwise $VISUAL, then $EDITOR, then the
                first of nvim, vim, nano, vi, notepad found on $PATH
`)
}

func formatSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%dB", size)
	}

	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}

	return fmt.Sprintf("%.1f%cB", float64(size)/float64(div), "KMGT"[exp])
}

func formatAge(modTime time.Time) string {
	elapsed := time.Since(modTime)
	switch {
	case elapsed < time.Minute:
		return "just now"
	case elapsed < time.Hour:
		return fmt.Sprintf("%dm ago", int(elapsed.Minutes()))
	case elapsed < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(elapsed.Hours()))
	case elapsed < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(elapsed.Hours()/24))
	default:
		return modTime.Format("2006-01-02")
	}
}
