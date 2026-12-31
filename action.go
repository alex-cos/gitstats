package main

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

func cmdListCommits(flags []cli.Flag) *cli.Command {
	return &cli.Command{
		Name:      "commits",
		Usage:     "list all commits",
		UsageText: "gitstats commits <options>",
		Action: func(c context.Context, cmd *cli.Command) error {
			repo, err := Repository(cmd.String("path"), cmd.String("url"))
			if err != nil {
				return err
			}
			author := strings.ToLower(cmd.String("author"))
			s, u := parseTimes(cmd)
			commits, err := RetrieveCommits(repo, author, s, u, true)
			if err != nil {
				return err
			}
			statistics := ProduceStats(commits)
			SortStats(statistics, "when", cmd.String("sort"))
			PrintStatistics(statistics, "2006-01-02 15:04:05")
			return nil
		},
		Flags: flags,
	}
}

func cmdByDay(flags []cli.Flag) *cli.Command {
	return &cli.Command{
		Name:      "day",
		Usage:     "aggregate git statistics by day",
		UsageText: "gitstats day <options>",
		Action: func(c context.Context, cmd *cli.Command) error {
			repo, err := Repository(cmd.String("path"), cmd.String("url"))
			if err != nil {
				return err
			}
			author := strings.ToLower(cmd.String("author"))
			s, u := parseTimes(cmd)
			commits, err := RetrieveCommits(repo, author, s, u, true)
			if err != nil {
				return err
			}
			statistics := ProduceStats(commits)
			statistics = AggregByDay(statistics)
			SortStats(statistics, "when", cmd.String("sort"))
			PrintStatistics(statistics, "2006-01-02")
			return nil
		},
		Flags: flags,
	}
}

func cmdByAuthor(flags []cli.Flag) *cli.Command {
	return &cli.Command{
		Name:      "author",
		Usage:     "aggregate git statistics by author",
		UsageText: "gitstats author <options>",
		Action: func(c context.Context, cmd *cli.Command) error {
			repo, err := Repository(cmd.String("path"), cmd.String("url"))
			if err != nil {
				return err
			}
			author := strings.ToLower(cmd.String("author"))
			s, u := parseTimes(cmd)
			commits, err := RetrieveCommits(repo, author, s, u, true)
			if err != nil {
				return err
			}
			statistics := ProduceStats(commits)
			statistics = AggregByAuthor(statistics)
			SortStats(statistics, "author", cmd.String("sort"))
			PrintStatistics(statistics, "2006-01-02")
			return nil
		},
		Flags: flags,
	}
}

// heatMapMetric returns how a heatmap cell shows the metric of that name, nil
// being the number of commits, and whether it needs the file statistics.
func heatMapMetric(name string) (func(*Statistic) string, bool, error) {
	var count func(*Statistic) int64

	switch strings.ToLower(strings.TrimSpace(name)) {
	case "commits":
		return nil, false, nil
	case "additions":
		count = func(s *Statistic) int64 { return s.Additions }
	case "deletions":
		count = func(s *Statistic) int64 { return s.Deletions }
	default:
		return nil, false, errors.New("must be 'commits', 'additions' or 'deletions'")
	}

	display := func(s *Statistic) string {
		return strconv.FormatInt(count(s), 10)
	}

	return display, true, nil
}

// heatMapFlags adds the flags of the heatmap commands to the common ones.
func heatMapFlags(flags []cli.Flag) []cli.Flag {
	all := append(slices.Clone(flags), &cli.StringFlag{
		Name:    "metric",
		Usage:   "value of the cells: 'commits', 'additions' or 'deletions'",
		Aliases: []string{"m"},
		Value:   "commits",
		Validator: func(value string) error {
			_, _, err := heatMapMetric(value)
			return err
		},
	})
	sort.Sort(cli.FlagsByName(all))

	return all
}

// heatMapData reads what a heatmap command shows.
func heatMapData(cmd *cli.Command) (*Statistics, func(*Statistic) string, error) {
	display, withStats, err := heatMapMetric(cmd.String("metric"))
	if err != nil {
		return nil, nil, err
	}
	repo, err := Repository(cmd.String("path"), cmd.String("url"))
	if err != nil {
		return nil, nil, err
	}
	author := strings.ToLower(cmd.String("author"))
	s, u := parseTimes(cmd)
	commits, err := RetrieveCommits(repo, author, s, u, withStats)
	if err != nil {
		return nil, nil, err
	}

	return ProduceStats(commits), display, nil
}

func cmdHeatMapDayHour(flags []cli.Flag) *cli.Command {
	return &cli.Command{
		Name:      "hm-day",
		Usage:     "aggregate git statistics by heatmap day/hour",
		UsageText: "gitstats hm-day <options>",
		Aliases:   []string{"heatmap"},
		Action: func(c context.Context, cmd *cli.Command) error {
			statistics, display, err := heatMapData(cmd)
			if err != nil {
				return err
			}
			PrintHeatMapDayHour(HeatMapDayHour(statistics), display)
			return nil
		},
		Flags: heatMapFlags(flags),
	}
}

func cmdHeatMapMonthDay(flags []cli.Flag) *cli.Command {
	return &cli.Command{
		Name:      "hm-month",
		Usage:     "aggregate git statistics by heatmap month/day",
		UsageText: "gitstats hm-month <options>",
		Aliases:   []string{"heatmap2"},
		Action: func(c context.Context, cmd *cli.Command) error {
			statistics, display, err := heatMapData(cmd)
			if err != nil {
				return err
			}
			PrintHeatMapMonthDay(HeatMapMonthDay(statistics), display)
			return nil
		},
		Flags: heatMapFlags(flags),
	}
}

func cmdListTags(flags []cli.Flag) *cli.Command {
	return &cli.Command{
		Name:      "tags",
		Usage:     "list all tags",
		UsageText: "gitstats tags <options>",
		Action: func(c context.Context, cmd *cli.Command) error {
			repo, err := Repository(cmd.String("path"), cmd.String("url"))
			if err != nil {
				return err
			}
			tags, err := retrieveTags(repo, cmd.String("sort"))
			if err != nil {
				return err
			}
			PrintTags(tags, "2006-01-02 15:04:05")
			return nil
		},
		Flags: flags,
	}
}

func parseTimes(cmd *cli.Command) (*time.Time, *time.Time) {
	since := cmd.Timestamp("since")
	until := cmd.Timestamp("until")
	s := &since
	if since.Equal(time.Time{}) {
		s = nil
	}
	// --until names a day, which is part of the range.
	end := until.AddDate(0, 0, 1).Add(-time.Nanosecond)
	u := &end
	if until.Equal(time.Time{}) {
		u = nil
	}
	return s, u
}
