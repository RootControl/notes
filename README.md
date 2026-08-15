# Notes CLI

A simple Go-based CLI tool to manage markdown notes from your terminal.

- Automatically creates and stores notes in `~/notes-app`
- Opens notes in your `$EDITOR`
- Lists, searches, renames and deletes notes

## Features

- Create or open a note with a single argument
- Auto-add `.md` extension if none provided
- List notes newest-first, with size and last-modified time
- Full-text search across all notes
- Rename and delete notes
- Organize notes in subdirectories (`notes work/todo`)
- Uses your configured editor, with sensible fallbacks
- Notes directory and files are created private to your user (`0700` / `0600`)
- Cross-platform — works on Linux, macOS and Windows

## Installation

1. Clone the repository

2. Build the binary:
```bash
go build -o notes
```

3. (Optional) Move it to your `$PATH` for global usage:
```bash
sudo mv notes /usr/local/bin/
```

## Usage

| Command                | Description                                       |
| ---------------------- | ------------------------------------------------- |
| `notes`                | List all notes, newest first                      |
| `notes <name>`         | Create or open a note                             |
| `notes list [filter]`  | List notes, optionally filtered by name           |
| `notes open <name>`    | Create or open a note (also `new`, `edit`)        |
| `notes cat <name>`     | Print a note to stdout (also `show`)              |
| `notes search <query>` | Search note contents, case-insensitively (`grep`) |
| `notes mv <old> <new>` | Rename a note (also `rename`)                     |
| `notes rm <name>...`   | Delete one or more notes (also `delete`)          |
| `notes path [name]`    | Print the notes directory, or a note's full path  |
| `notes help`           | Show help (also `-h`, `--help`)                   |
| `notes version`        | Show the version (also `-v`, `--version`)         |

To open a note whose name collides with a command, use `open`:
`notes open list` edits `list.md`.

## Examples

```bash
notes                      # List all notes
notes journal              # Create/open journal.md
notes ideas.txt            # Create/open ideas.txt
notes work/standup         # Create/open work/standup.md
notes search "action item" # Find every line mentioning it
notes mv journal archive/2026-journal
notes rm scratch
```

Listing output looks like:

```
work/todo.md    212B  12m ago
journal.md      1.4KB  3d ago
meeting.md      680B   2026-06-02
```

Search output is `file:line: text`, so it pipes cleanly:

```bash
notes search TODO | wc -l
```

## Notes Directory

All notes are stored in:

```bash
~/notes-app/
```

This folder is created automatically if it doesn't exist, with `0700`
permissions. Set `NOTES_DIR` to store them somewhere else — a synced folder,
for example:

```bash
export NOTES_DIR="$HOME/Dropbox/notes"
```

Note names are always resolved *inside* the notes directory. Absolute paths and
names that climb out of it (`../../.ssh/config`) are rejected. Hidden files are
neither created nor listed.

## Editor

The editor is chosen from, in order:

1. `$NOTES_EDITOR`
2. `$VISUAL`
3. `$EDITOR`
4. the first of `nvim`, `vim`, `nano`, `vi`, `notepad` found on your `$PATH`

Editor arguments are supported, so `export NOTES_EDITOR="code --wait"` works.

A newly created note that you close without writing anything to is discarded,
so aborted edits don't leave empty files behind.

## Development

```bash
go test ./...
```

## Requirements

- [Go](https://golang.org/doc/install) 1.24+
- A terminal editor on your `$PATH` (or `$EDITOR` set)
