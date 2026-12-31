package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// printedTable runs a command and returns the rows it prints, header excluded,
// with their fields separated by one space.
func printedTable(t *testing.T, args ...string) []string {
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

	rows := []string{}
	for line := range strings.Lines(string(output)) {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "---") || fields[0] == "FILE" {
			continue
		}
		rows = append(rows, strings.Join(fields, " "))
	}
	return rows
}

// commitAs commits what is staged as the given author, some days after the
// first commits.
func (r *testRepo) commitAs(author string, day int) {
	r.t.Helper()

	signature := testSignature()
	signature.Name = author
	signature.When = signature.When.AddDate(0, 0, day)
	_, err := r.wt.Commit(author, &git.CommitOptions{Author: signature})
	require.NoError(r.t, err)
}

// write creates or replaces a file of the given number of lines and stages it.
func (r *testRepo) write(name string, lines int) {
	r.t.Helper()

	path := filepath.Join(r.dir, name)
	require.NoError(r.t, os.MkdirAll(filepath.Dir(path), 0o750))
	content := []byte(strings.Repeat(name+"\n", lines))
	require.NoError(r.t, os.WriteFile(path, content, 0o600))
	_, err := r.wt.Add(name)
	require.NoError(r.t, err)
}

// newFilesRepo builds a history with a file changed by two authors, one renamed
// by the second author between two changes of the first, a deleted one and one
// in an excluded directory.
func newFilesRepo(t *testing.T) *testRepo {
	t.Helper()

	r := newTestRepo(t)
	r.write("core.go", 10)
	r.write("util.go", 3)
	r.write("old.go", 7)
	r.write("vendor/lib.go", 5)
	r.commitAs("Test", 0)

	r.write("core.go", 12)
	r.commitAs("Zed", 1)

	_, err := r.wt.Move("util.go", "pkg-helper.go")
	require.NoError(t, err)
	r.commitAs("Zed", 2)

	// Appending a line keeps the content written under the former name.
	content := []byte(strings.Repeat("util.go\n", 3) + "more\n")
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, "pkg-helper.go"), content, 0o600))
	_, err = r.wt.Add("pkg-helper.go")
	require.NoError(t, err)
	r.commitAs("Test", 3)

	_, err = r.wt.Remove("old.go")
	require.NoError(t, err)
	r.commitAs("Test", 4)

	return r
}

//nolint:paralleltest // Changes os.Stdout.
func TestFilesCommand(t *testing.T) {
	r := newFilesRepo(t)
	run := func(args ...string) []string {
		return printedTable(t, append([]string{"files", "--path", r.dir}, args...)...)
	}

	// Columns: file, commits, authors, additions, deletions.
	core := "core.go 2 2 12 0"
	helper := "pkg-helper.go 3 2 4 0"
	assert.Equal(t, []string{helper, core}, run())
	assert.Equal(t, []string{core, helper}, run("--sort-by", "additions"))
	assert.Equal(t, []string{core, helper}, run("--sort-by", "name"))
	assert.Equal(t, []string{helper}, run("--limit", "1"))
	// The history under the former name is kept when the rename itself is left
	// out by a filter.
	assert.Equal(t, []string{"pkg-helper.go 2 1 4 0", "core.go 1 1 10 0"},
		run("--author", "test"))
	assert.Equal(t, []string{"core.go 1 1 10 0", "pkg-helper.go 1 1 3 0"},
		run("--until", "2024-03-01"))
}

func TestCurrentName(t *testing.T) {
	t.Parallel()

	renames := map[string][]string{"a": {"b"}, "b": {"a", "c"}, "x": {"y"}}
	exists := func(name string) bool { return name == "c" }

	got, found := currentName("a", renames, exists)
	assert.True(t, found)
	assert.Equal(t, "c", got)

	// A deleted file, renamed or not, has no current name.
	_, found = currentName("x", renames, exists)
	assert.False(t, found)
}
