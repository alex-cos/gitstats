package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSortStats(t *testing.T) {
	t.Parallel()

	day := func(d int) time.Time { return time.Date(2024, 3, d, 0, 0, 0, 0, time.UTC) }
	sorted := func(column, direction string) []string {
		statistics := &Statistics{Data: []*Statistic{
			{Who: "ann", When: day(3), Commits: 1, ModifiedFiles: 3, Additions: 5, Deletions: 1},
			{Who: "bob", When: day(1), Commits: 3, ModifiedFiles: 1, Additions: 5, Deletions: 2},
			{Who: "cat", When: day(2), Commits: 2, ModifiedFiles: 2, Additions: 9, Deletions: 3},
		}}
		SortStats(statistics, column, direction)

		names := []string{}
		for _, s := range statistics.Data {
			names = append(names, s.Who)
		}
		return names
	}

	// Counts go from the largest, dates and names from the smallest.
	assert.Equal(t, []string{"bob", "cat", "ann"}, sorted("commits", ""))
	assert.Equal(t, []string{"ann", "cat", "bob"}, sorted("files", ""))
	assert.Equal(t, []string{"cat", "bob", "ann"}, sorted("deletions", ""))
	assert.Equal(t, []string{"bob", "cat", "ann"}, sorted("date", ""))
	assert.Equal(t, []string{"ann", "bob", "cat"}, sorted("name", ""))
	// The direction can be forced.
	assert.Equal(t, []string{"ann", "cat", "bob"}, sorted("commits", "ASC"))
	assert.Equal(t, []string{"cat", "bob", "ann"}, sorted("name", "desc"))
	// Equal rows keep their order, in both directions.
	assert.Equal(t, []string{"cat", "ann", "bob"}, sorted("additions", "desc"))
	assert.Equal(t, []string{"ann", "bob", "cat"}, sorted("additions", "asc"))
}

// firstColumn runs a command and returns the first field of each row it prints.
func firstColumn(t *testing.T, args ...string) []string {
	t.Helper()

	f, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	require.NoError(t, err)
	defer f.Close()

	stdout := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = stdout }()

	require.NoError(t, runApp(t, args...))

	_, err = f.Seek(0, io.SeekStart)
	require.NoError(t, err)
	output, err := io.ReadAll(f)
	require.NoError(t, err)

	column := []string{}
	for line := range strings.Lines(string(output)) {
		fields := strings.Fields(line)
		// Skip the header, the line below it and the blank ones.
		if len(fields) == 0 || strings.HasPrefix(fields[0], "---") ||
			fields[0] == "WHO" || fields[0] == "NAME" || fields[0] == "WHEN" {
			continue
		}
		column = append(column, fields[0])
	}
	return column
}

//nolint:paralleltest // Changes os.Stdout.
func TestSortByAndLimit(t *testing.T) {
	r := newTestRepo(t)
	r.commit("a", 9)
	zed := testSignature()
	zed.Name = "Zed"
	zed.When = zed.When.AddDate(0, 0, 1)
	for _, message := range []string{"b", "c"} {
		_, err := r.wt.Commit(message, &git.CommitOptions{Author: zed, AllowEmptyCommits: true})
		require.NoError(t, err)
	}
	for _, tag := range []string{"v1", "v2"} {
		_, err := r.repo.CreateTag(tag, r.commit(tag, 1), nil)
		require.NoError(t, err)
	}

	run := func(args ...string) []string {
		return firstColumn(t, append(args, "--path", r.dir)...)
	}

	assert.Equal(t, []string{"test", "zed"}, run("author"))
	assert.Equal(t, []string{"test", "zed"}, run("author", "--sort-by", "additions"))
	assert.Equal(t, []string{"zed", "test"}, run("author", "--sort-by", "Commits", "--sort", "asc"))
	assert.Equal(t, []string{"test"}, run("author", "--sort-by", "commits", "--limit", "1"))
	assert.Equal(t, []string{"test", "zed"}, run("author", "--limit", "10"))
	assert.Equal(t, []string{"2024-03-02"}, run("day", "--sort", "desc", "-n", "1"))
	assert.Equal(t, []string{"2024-03-01"}, run("day", "--sort-by", "additions", "-n", "1"))
	assert.Len(t, run("commits", "--limit", "2"), 2)
	assert.Equal(t, []string{"v1"}, run("tags", "--limit", "1"))
}

func TestSortByAndLimitRejectValues(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"author", "--sort-by", "date"}, "must be one of 'name'"},
		{[]string{"commits", "--sort-by", "commits"}, "must be one of 'date'"},
		{[]string{"day", "--sort-by", "name"}, "must be one of 'date'"},
		{[]string{"author", "--limit", "-1"}, "must not be negative"},
		{[]string{"hm-day", "--limit", "1"}, "not defined"},
	} {
		require.ErrorContains(t, runApp(t, test.args...), test.want, test.args)
	}
}
