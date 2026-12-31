package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// printedCell runs a command and returns a cell of the printed row whose first
// field is row. Columns are counted from the one after that field.
func printedCell(t *testing.T, row string, column int, args ...string) string {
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

	for line := range strings.Lines(string(output)) {
		fields := strings.Fields(line)
		if len(fields) > column+1 && fields[0] == row {
			return fields[column+1]
		}
	}
	require.Failf(t, "row not found", "no row %q in:\n%s", row, output)

	return ""
}

//nolint:paralleltest // Changes os.Stdout.
func TestHeatMapMetric(t *testing.T) {
	// Both commits are made on Friday 1 March 2024 at 12:00 UTC: the first one
	// adds 7 lines, the second one removes 3 of them.
	r := newTestRepo(t)
	r.commit("a", 7)
	r.commit("a", 4)

	for _, test := range []struct {
		args []string
		want string
	}{
		{args: nil, want: "2"},
		{args: []string{"--metric", "commits"}, want: "2"},
		{args: []string{"--metric", "additions"}, want: "7"},
		{args: []string{"--metric", "DELETIONS"}, want: "3"},
	} {
		day := append([]string{"hm-day", "--path", r.dir}, test.args...)
		assert.Equal(t, test.want, printedCell(t, "Friday", 12, day...), day)

		month := append([]string{"hm-month", "--path", r.dir}, test.args...)
		assert.Equal(t, test.want, printedCell(t, "March", 5, month...), month)
	}
}

func TestHeatMapMetricRejectsUnknownValue(t *testing.T) {
	t.Parallel()

	for _, command := range []string{"hm-day", "hm-month"} {
		err := runApp(t, command, "--metric", "files")

		require.ErrorContains(t, err, "'commits', 'additions' or 'deletions'", command)
	}
}
