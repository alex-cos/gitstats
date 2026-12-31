package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// printedRows returns the first two columns of each dated row printed for the
// statistics.
func printedRows(t *testing.T, statistics *Statistics) []string {
	t.Helper()

	f, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	check(t, err)
	defer f.Close()

	stdout := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = stdout }()

	PrintStatistics(statistics, "2006-01-02")

	_, err = f.Seek(0, io.SeekStart)
	check(t, err)
	output, err := io.ReadAll(f)
	check(t, err)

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
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAggregByDayWithoutCommit(t *testing.T) {
	t.Parallel()

	got := AggregByDay(ProduceStats(Commits{}))

	if len(got.Data) != 0 {
		t.Errorf("got %d rows, want none", len(got.Data))
	}
}
