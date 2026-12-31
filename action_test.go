package main

import (
	"context"
	"testing"
	"time"

	"github.com/urfave/cli/v3"
)

func TestParseTimesIncludesTheUntilDay(t *testing.T) {
	t.Parallel()

	var since, until *time.Time

	config := cli.TimestampConfig{Layouts: []string{"2006-01-02"}}
	cmd := &cli.Command{
		Flags: []cli.Flag{
			&cli.TimestampFlag{Name: "since", Config: config},
			&cli.TimestampFlag{Name: "until", Config: config},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			since, until = parseTimes(cmd)
			return nil
		},
	}
	check(t, cmd.Run(t.Context(), []string{"gitstats", "--until", "2024-03-02"}))

	if since != nil {
		t.Errorf("got since %v, want none", since)
	}
	want := time.Date(2024, 3, 2, 23, 59, 59, 999999999, time.UTC)
	if until == nil || !until.Equal(want) {
		t.Errorf("got until %v, want %v", until, want)
	}
}
