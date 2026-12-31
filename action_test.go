package main

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	require.NoError(t, cmd.Run(t.Context(), []string{"gitstats", "--until", "2024-03-02"}))

	assert.Nil(t, since)
	require.NotNil(t, until)
	want := time.Date(2024, 3, 2, 23, 59, 59, 999999999, time.UTC)
	assert.WithinDuration(t, want, *until, 0)
}
