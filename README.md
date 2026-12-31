# gitstats

[![Go Version](https://img.shields.io/badge/Go-1.26%2B-blue)](https://go.dev/)
[![Test Status](https://github.com/alex-cos/gitstats/actions/workflows/test.yml/badge.svg)](https://github.com/alex-cos/gitstats/actions/workflows/test.yml)
[![Lint Status](https://github.com/alex-cos/gitstats/actions/workflows/lint.yml/badge.svg)](https://github.com/alex-cos/gitstats/actions/workflows/lint.yml)
[![License](https://img.shields.io/badge/License-MIT-green)](LICENSE)
[![Go Report Card](https://goreportcard.com/badge/github.com/alex-cos/gitstats)](https://goreportcard.com/report/github.com/alex-cos/gitstats)

A command-line tool written in Go that produces statistics for a Git repository.

## Features

- **List commits** — Display all commits with author, email, date, additions, deletions, and file count.
- **Aggregate by day** — Group commit statistics per calendar day.
- **Aggregate by author** — Group commit statistics per author.
- **Heatmap day/hour** — Generate a day-of-week / hour heatmap of commit activity.
- **Heatmap month/day** — Generate a month / day-of-week heatmap of commit activity.
- **Most changed files** — Rank files by commits, authors or lines, following renames.
- **List tags** — Display all tags with hash, author, and date.

## Usage

```bash
gitstats [command] [options]
```

### Global options

| Flag | Alias | Description |
| ------ | ------- | ------------- |
| `--path` | `-p` | Path to a local Git repository. Defaults to current directory. |
| `--url` | `-u` | URL of a remote Git repository to clone. Cannot be used with `--path`. |
| `--author` | `-a` | Filter commits by author name (case-insensitive). |
| `--branch` | `-b` | Read the history of a branch, tag or commit instead of the current one. |
| `--all` | | Read the history of every local branch, remote branch and tag. Cannot be used with `--branch`. |
| `--since` | `--after` | Include commits after this date (format: `2006-01-02` or `2006/01/02`). |
| `--until` | `--before` | Include commits up to and including this date (format: `2006-01-02` or `2006/01/02`). |
| `--sort` | `-s` | Sort direction: `asc` or `desc`. Defaults to `desc` when sorting on a count, to `asc` otherwise. |
| `--version` | | Show version and build date. |

`--branch` and `--all` do not apply to the `tags` command. With `--all`, a commit
shared by several branches is counted once, but a rebased or squashed copy is a
different commit and is counted as well.

### Commands

#### `commits`

List all commits of the repository.

```bash
gitstats commits --path /path/to/repo
gitstats commits --since 2024-01-01 --until 2024-06-30
```

#### `day`

Aggregate commit statistics by day.

```bash
gitstats day --path /path/to/repo --sort desc
```

#### `author`

Aggregate commit statistics by author.

```bash
gitstats author --path /path/to/repo
```

#### Sorting and limiting the tables

`--sort-by` chooses the column to sort on. `--limit` (or `-n`) only shows the
first rows.

| Command | `--sort-by` values, the first one being the default | `--limit` |
| ------- | ---------------------------------------------------- | --------- |
| `commits` | `date`, `files`, `additions`, `deletions` | yes |
| `day` | `date`, `commits`, `files`, `additions`, `deletions` | yes |
| `author` | `name`, `commits`, `files`, `additions`, `deletions` | yes |
| `files` | `commits`, `name`, `authors`, `additions`, `deletions` | yes |
| `tags` | sorted by date | yes |

```bash
gitstats author --sort-by commits --limit 5
gitstats commits --sort desc --limit 10
```

#### `hm-day`

Generate a day-of-week / hour heatmap of commit activity (7 rows × 24 columns).

```bash
gitstats hm-day --path /path/to/repo
```

#### `hm-month`

Generate a month / day-of-week heatmap of commit activity (12 rows × 7 columns).

```bash
gitstats hm-month --path /path/to/repo
```

#### Heatmap options

Both heatmaps count commits by default. `--metric` (or `-m`) shows the added or
deleted lines instead: `commits`, `additions` or `deletions`.

```bash
gitstats hm-day --metric additions
gitstats hm-month --metric deletions
```

#### `files`

List the most changed files, with the number of commits and authors that touched
each one. Renamed files keep their history, deleted files and excluded paths are
left out, and binary files are not counted.

```bash
gitstats files --limit 10
gitstats files --since 2024-01-01 --sort-by authors
```

#### `tags`

List all tags of the repository.

```bash
gitstats tags --path /path/to/repo
```

### Remote repository

You can pass a URL instead of a local path:

```bash
gitstats commits --url https://github.com/user/repo.git
```

## Excluded paths

Files inside directories with these names are excluded from the file and line
counts. A renamed file is judged on its new path.

- `bin`
- `node_modules`
- `build`
- `dist`
- `tmp`
- `vendor`
- `__pycache__`

## Development

### Prerequisites

- Go 1.26+
- [golangci-lint](https://golangci-lint.run/) (for linting)

### Makefile targets

| Target | Description |
| -------- | ------------- |
| `make build` | Build the binary |
| `make test` | Run tests |
| `make lint` | Run golangci-lint |
| `make critic` | Run go-critic |
| `make deadcode` | Run deadcode detection |
| `make doc` | Start godoc server on `:8085` |
| `make clean` | Remove build artifacts and vendor |
| `make install-tools` | Install development tools |
