package main

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runApp runs the command line with the given arguments, discarding its help.
func runApp(t *testing.T, args ...string) error {
	t.Helper()

	app := newApp()
	app.Writer = io.Discard
	app.ErrWriter = io.Discard
	for _, cmd := range app.Commands {
		cmd.Writer = io.Discard
		cmd.ErrWriter = io.Discard
	}

	return app.Run(t.Context(), append([]string{"gitstats"}, args...))
}

func TestSortDirection(t *testing.T) {
	t.Parallel()

	r := newTestRepo(t)
	r.commit("a", 1)

	// An empty author filter result keeps the test output quiet.
	run := func(args ...string) error {
		return runApp(t, append(args, "--path", r.dir, "--author", "nobody")...)
	}

	require.ErrorContains(t, run("commits", "--sort", "sideways"), "'asc' or 'desc'")
	require.ErrorContains(t, run("--sort", "sideways", "commits"), "'asc' or 'desc'")
	assert.NoError(t, validateSort("DESC"))
	assert.NoError(t, validateSort(" asc "))
}

func TestPathAndURLAreExclusive(t *testing.T) {
	t.Parallel()

	_, err := Repository("some/path", "https://example.test/repo.git")

	assert.ErrorContains(t, err, "cannot be used together")
}

func TestRepositoryErrorNamesThePath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	_, err := Repository(dir, "")

	assert.ErrorContains(t, err, "cannot open repository")
	assert.ErrorContains(t, err, dir)
}

func TestRetrieveCommitsOfEmptyRepository(t *testing.T) {
	t.Parallel()

	r := newTestRepo(t)

	_, err := RetrieveCommits(r.repo, Selection{WithStats: true})

	assert.ErrorContains(t, err, "no commit")
}
