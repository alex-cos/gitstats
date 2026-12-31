package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// printedRows returns the first two columns of each dated row printed for the
// statistics.
func printedRows(t *testing.T, statistics *Statistics) []string {
	t.Helper()

	f, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	require.NoError(t, err)
	defer f.Close()

	stdout := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = stdout }()

	PrintStatistics(statistics, "2006-01-02")

	_, err = f.Seek(0, io.SeekStart)
	require.NoError(t, err)
	output, err := io.ReadAll(f)
	require.NoError(t, err)

	rows := []string{}
	for line := range strings.Lines(string(output)) {
		fields := strings.Fields(line)
		if len(fields) > 1 && strings.HasPrefix(fields[0], "20") {
			rows = append(rows, fields[0]+" "+fields[1])
		}
	}
	return rows
}

//nolint:paralleltest // Changes time.Local and os.Stdout.
func TestAggregByDayAcrossTimeZones(t *testing.T) {
	// Printing must not depend on the zone of the machine.
	local := time.Local
	time.Local = time.FixedZone("test", -8*3600)
	defer func() { time.Local = local }()

	at := func(day, hour, offsetMinutes int) *Commit {
		zone := time.FixedZone("", offsetMinutes*60)
		return &Commit{When: time.Date(2024, 3, day, hour, 0, 0, 0, zone)}
	}
	commits := Commits{
		at(1, 10, 60),
		at(1, 15, 120),
		at(2, 10, 330),
		at(2, 11, 330),
		at(4, 0, 540),
	}

	got := printedRows(t, AggregByDay(ProduceStats(commits)))

	want := []string{"2024-03-01 2", "2024-03-02 2", "2024-03-03 0", "2024-03-04 1"}
	assert.Equal(t, want, got)
}

// modifiedFiles counts the files kept out of a commit changing only this one.
func modifiedFiles(name string) int64 {
	commit := &Commit{FileStats: FileStats{{Name: name, Addition: 1}}}

	return ProduceStats(Commits{commit}).Data[0].ModifiedFiles
}

func TestProduceStatsExcludesDirectoriesOnly(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"build", "bin", "scripts/build", "src/builder/a.go"} {
		assert.Equal(t, int64(1), modifiedFiles(name), "%q must be counted", name)
	}
	for _, name := range []string{"build/a.o", "web/node_modules/x/index.js", "vendor/a.go"} {
		assert.Equal(t, int64(0), modifiedFiles(name), "%q must be excluded", name)
	}
}

func TestProduceStatsFiltersRenamesOnTheNewPath(t *testing.T) {
	t.Parallel()

	assert.Equal(t, int64(0), modifiedFiles("src/a.go => vendor/a.go"))
	assert.Equal(t, int64(1), modifiedFiles("vendor/a.go => src/a.go"))
}

func TestAggregByDayWithoutCommit(t *testing.T) {
	t.Parallel()

	got := AggregByDay(ProduceStats(Commits{}))

	assert.Empty(t, got.Data)
}
