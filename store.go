package main

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// defaultExtension is appended to note names that have no extension.
	defaultExtension = ".md"

	// dirName is the notes directory created under the user's home directory
	// when NOTES_DIR is not set.
	dirName = "notes-app"

	// dirPerm keeps the notes directory private to its owner.
	dirPerm = 0o700
	// filePerm keeps individual notes private to their owner.
	filePerm = 0o600
)

// ErrNotFound is returned when a note does not exist.
var ErrNotFound = errors.New("note not found")

// Store is a directory of notes on disk.
type Store struct {
	Dir string
}

// Note describes a single note in the store.
type Note struct {
	// Name is the note's path relative to the store directory, slash separated.
	Name    string
	Size    int64
	ModTime time.Time
}

// Match is a single line of a note matching a search query.
type Match struct {
	Note string
	Line int
	Text string
}

// NewStore resolves the notes directory and makes sure it exists. dir wins when
// non-empty, then $NOTES_DIR, then ~/notes-app.
func NewStore(dir string) (*Store, error) {
	if dir == "" {
		dir = strings.TrimSpace(os.Getenv("NOTES_DIR"))
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("getting home directory: %w", err)
		}
		dir = filepath.Join(home, dirName)
	}

	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolving notes directory %q: %w", dir, err)
	}
	if err := os.MkdirAll(abs, dirPerm); err != nil {
		return nil, fmt.Errorf("creating notes directory: %w", err)
	}

	return &Store{Dir: abs}, nil
}

// Resolve turns a user supplied note name into an absolute path inside the
// store. It rejects anything that would escape the notes directory.
func (s *Store) Resolve(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("note name cannot be empty")
	}
	if filepath.IsAbs(name) || strings.HasPrefix(name, "~") {
		return "", fmt.Errorf("note name must be relative to the notes directory: %q", name)
	}

	// Names are relative paths, so accept both separators regardless of platform.
	name = filepath.FromSlash(name)
	if base := filepath.Base(name); strings.HasPrefix(base, ".") {
		return "", fmt.Errorf("note name cannot start with %q: %q", ".", name)
	}
	if filepath.Ext(name) == "" {
		name += defaultExtension
	}

	full := filepath.Join(s.Dir, name)
	rel, err := filepath.Rel(s.Dir, full)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("note name escapes the notes directory: %q", name)
	}

	return full, nil
}

// name converts an absolute path inside the store back into a note name.
func (s *Store) name(path string) string {
	rel, err := filepath.Rel(s.Dir, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

// path is the inverse of name. It takes a name the store itself produced, so
// unlike Resolve it neither validates nor adds an extension.
func (s *Store) path(name string) string {
	return filepath.Join(s.Dir, filepath.FromSlash(name))
}

// List returns the notes in the store, most recently modified first. Hidden
// files and directories are skipped. A non-empty filter keeps only notes whose
// name contains it, case-insensitively.
func (s *Store) List(filter string) ([]Note, error) {
	filter = strings.ToLower(strings.TrimSpace(filter))

	var notes []Note
	err := filepath.WalkDir(s.Dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == s.Dir {
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}
		name := s.name(path)
		if filter != "" && !strings.Contains(strings.ToLower(name), filter) {
			return nil
		}

		notes = append(notes, Note{Name: name, Size: info.Size(), ModTime: info.ModTime()})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading notes directory: %w", err)
	}

	sort.Slice(notes, func(i, j int) bool {
		if notes[i].ModTime.Equal(notes[j].ModTime) {
			return notes[i].Name < notes[j].Name
		}
		return notes[i].ModTime.After(notes[j].ModTime)
	})

	return notes, nil
}

// Create makes an empty note and reports whether it had to be created. It never
// truncates an existing note.
func (s *Store) Create(path string) (created bool, err error) {
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return false, fmt.Errorf("creating note directory: %w", err)
	}

	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, filePerm)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return false, nil
		}
		return false, fmt.Errorf("creating note: %w", err)
	}
	if err := file.Close(); err != nil {
		return true, fmt.Errorf("creating note: %w", err)
	}

	return true, nil
}

// IsEmpty reports whether the note at path holds no bytes.
func (s *Store) IsEmpty(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return info.Size() == 0, nil
}

// Remove deletes a note.
func (s *Store) Remove(name string) error {
	path, err := s.Resolve(name)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %s", ErrNotFound, s.name(path))
		}
		return fmt.Errorf("removing note: %w", err)
	}
	s.pruneEmptyDirs(filepath.Dir(path))
	return nil
}

// pruneEmptyDirs removes directories left empty by a delete or rename, walking
// up to (but never removing) the store root. Failures are not worth reporting:
// the note itself is already gone.
func (s *Store) pruneEmptyDirs(dir string) {
	for dir != s.Dir && strings.HasPrefix(dir, s.Dir+string(filepath.Separator)) {
		if err := os.Remove(dir); err != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

// Rename moves a note, refusing to overwrite an existing one.
func (s *Store) Rename(oldName, newName string) (string, error) {
	oldPath, err := s.Resolve(oldName)
	if err != nil {
		return "", err
	}
	newPath, err := s.Resolve(newName)
	if err != nil {
		return "", err
	}

	if _, err := os.Stat(oldPath); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("%w: %s", ErrNotFound, s.name(oldPath))
		}
		return "", fmt.Errorf("reading note: %w", err)
	}
	if _, err := os.Stat(newPath); err == nil {
		return "", fmt.Errorf("note already exists: %s", s.name(newPath))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("reading note: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(newPath), dirPerm); err != nil {
		return "", fmt.Errorf("creating note directory: %w", err)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return "", fmt.Errorf("renaming note: %w", err)
	}
	s.pruneEmptyDirs(filepath.Dir(oldPath))

	return s.name(newPath), nil
}

// Search returns every line across all notes containing query,
// case-insensitively.
func (s *Store) Search(query string) ([]Match, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("search query cannot be empty")
	}
	needle := strings.ToLower(query)

	notes, err := s.List("")
	if err != nil {
		return nil, err
	}

	var matches []Match
	for _, note := range notes {
		found, err := searchFile(s.path(note.Name), note.Name, needle)
		if err != nil {
			return nil, err
		}
		matches = append(matches, found...)
	}

	return matches, nil
}

func searchFile(path, name, needle string) ([]Match, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("reading note %s: %w", name, err)
	}
	defer file.Close()

	var matches []Match
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for line := 1; scanner.Scan(); line++ {
		text := scanner.Text()
		if strings.Contains(strings.ToLower(text), needle) {
			matches = append(matches, Match{Note: name, Line: line, Text: strings.TrimSpace(text)})
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading note %s: %w", name, err)
	}

	return matches, nil
}
