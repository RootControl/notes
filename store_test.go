package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()

	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	return store
}

func writeNote(t *testing.T, store *Store, name, content string) string {
	t.Helper()

	path := filepath.Join(store.Dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), filePerm); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	return path
}

func TestNewStorePrefersNotesDirEnv(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "from-env")
	t.Setenv("NOTES_DIR", dir)

	store, err := NewStore("")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if store.Dir != dir {
		t.Fatalf("Dir = %q, want %q", store.Dir, dir)
	}

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != dirPerm {
		t.Errorf("directory permissions = %o, want %o", perm, dirPerm)
	}
}

func TestResolveAddsDefaultExtension(t *testing.T) {
	store := newTestStore(t)

	for _, tc := range []struct{ name, want string }{
		{"journal", "journal.md"},
		{"ideas.txt", "ideas.txt"},
		{"  spaced  ", "spaced.md"},
		{"work/todo", filepath.Join("work", "todo.md")},
	} {
		got, err := store.Resolve(tc.name)
		if err != nil {
			t.Fatalf("Resolve(%q): %v", tc.name, err)
		}
		if want := filepath.Join(store.Dir, tc.want); got != want {
			t.Errorf("Resolve(%q) = %q, want %q", tc.name, got, want)
		}
	}
}

func TestResolveRejectsEscapingNames(t *testing.T) {
	store := newTestStore(t)

	names := []string{
		"",
		"   ",
		"..",
		".",
		"../escaped",
		"../../etc/passwd",
		"work/../../escaped",
		".hidden",
		".md",
		"~/escaped",
		filepath.Join(t.TempDir(), "absolute.md"),
	}

	for _, name := range names {
		if got, err := store.Resolve(name); err == nil {
			t.Errorf("Resolve(%q) = %q, want an error", name, got)
		}
	}
}

func TestCreateDoesNotTruncateExistingNote(t *testing.T) {
	store := newTestStore(t)
	path := writeNote(t, store, "journal.md", "keep me")

	created, err := store.Create(path)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created {
		t.Error("Create reported a new note for an existing file")
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(content) != "keep me" {
		t.Errorf("content = %q, want %q", content, "keep me")
	}
}

func TestCreateMakesParentDirectories(t *testing.T) {
	store := newTestStore(t)

	path, err := store.Resolve("work/2026/plan")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	created, err := store.Create(path)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !created {
		t.Error("Create reported an existing note for a new file")
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != filePerm {
		t.Errorf("file permissions = %o, want %o", perm, filePerm)
	}
}

func TestListSkipsHiddenEntriesAndSortsByModTime(t *testing.T) {
	store := newTestStore(t)

	writeNote(t, store, "old.md", "old")
	writeNote(t, store, "work/new.md", "new")
	writeNote(t, store, ".DS_Store", "junk")
	writeNote(t, store, ".git/config", "junk")

	old := filepath.Join(store.Dir, "old.md")
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	notes, err := store.List("")
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	var got []string
	for _, note := range notes {
		got = append(got, note.Name)
	}
	want := []string{"work/new.md", "old.md"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("List() = %v, want %v", got, want)
	}
}

func TestListFilter(t *testing.T) {
	store := newTestStore(t)
	writeNote(t, store, "journal.md", "")
	writeNote(t, store, "ideas.md", "")

	notes, err := store.List("JOUR")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(notes) != 1 || notes[0].Name != "journal.md" {
		t.Errorf("List(\"JOUR\") = %v, want [journal.md]", notes)
	}
}

func TestRemove(t *testing.T) {
	store := newTestStore(t)
	writeNote(t, store, "journal.md", "")

	if err := store.Remove("journal"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "journal.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("note still exists after Remove: %v", err)
	}

	err := store.Remove("missing")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Remove(missing) error = %v, want ErrNotFound", err)
	}
}

func TestRemovePrunesEmptyDirectories(t *testing.T) {
	store := newTestStore(t)
	writeNote(t, store, "work/2026/plan.md", "")
	writeNote(t, store, "work/kept.md", "")

	if err := store.Remove("work/2026/plan"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "work", "2026")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("empty directory kept: %v", err)
	}
	// Directories that still hold notes must survive, as must the store root.
	if _, err := os.Stat(filepath.Join(store.Dir, "work")); err != nil {
		t.Errorf("non-empty directory removed: %v", err)
	}

	if err := store.Remove("work/kept"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(store.Dir); err != nil {
		t.Errorf("store root removed: %v", err)
	}
}

func TestRenameRefusesToOverwrite(t *testing.T) {
	store := newTestStore(t)
	writeNote(t, store, "journal.md", "a")
	writeNote(t, store, "ideas.md", "b")

	if _, err := store.Rename("journal", "ideas"); err == nil {
		t.Fatal("Rename over an existing note succeeded, want an error")
	}
	if content, _ := os.ReadFile(filepath.Join(store.Dir, "ideas.md")); string(content) != "b" {
		t.Errorf("destination content = %q, want %q", content, "b")
	}

	name, err := store.Rename("journal", "archive/2026")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if name != "archive/2026.md" {
		t.Errorf("Rename returned %q, want %q", name, "archive/2026.md")
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "archive", "2026.md")); err != nil {
		t.Errorf("renamed note missing: %v", err)
	}

	if _, err := store.Rename("missing", "elsewhere"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Rename(missing) error = %v, want ErrNotFound", err)
	}
}

func TestSearch(t *testing.T) {
	store := newTestStore(t)
	writeNote(t, store, "journal.md", "first line\nremember the Milk\nlast line\n")
	writeNote(t, store, "ideas.md", "nothing here\n")

	matches, err := store.Search("milk")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("Search returned %d matches, want 1", len(matches))
	}
	if matches[0].Note != "journal.md" || matches[0].Line != 2 || matches[0].Text != "remember the Milk" {
		t.Errorf("match = %+v", matches[0])
	}

	if _, err := store.Search("   "); err == nil {
		t.Error("Search with an empty query succeeded, want an error")
	}
}

func TestSearchFindsNotesWithoutExtension(t *testing.T) {
	store := newTestStore(t)
	writeNote(t, store, "Makefile", "needle\n")

	matches, err := store.Search("needle")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(matches) != 1 || matches[0].Note != "Makefile" {
		t.Errorf("Search returned %+v, want a Makefile match", matches)
	}
}
