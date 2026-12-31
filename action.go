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

// selection reads the commits to analyse from the command line.
func selection(cmd *cli.Command, withStats bool) Selection {
	since, until := parseTimes(cmd)

	return Selection{
		Author:    strings.ToLower(cmd.String("author")),
		Branch:    cmd.String("branch"),
		All:       cmd.Bool("all"),
		Since:     since,
		Until:     until,
		WithStats: withStats,
	}
}

// loadCommits reads the commits selected on the command line.
func loadCommits(cmd *cli.Command, withStats bool) (Commits, error) {
	repo, err := Repository(cmd.String("path"), cmd.String("url"))
	if err != nil {
		return nil, err
	}

	return RetrieveCommits(repo, selection(cmd, withStats))
}

// loadFiles totals the changes of the files still present in the history read.
func loadFiles(cmd *cli.Command) ([]*FileSummary, error) {
	repo, err := Repository(cmd.String("path"), cmd.String("url"))
	if err != nil {
		return nil, err
	}
	sel := selection(cmd, true)
	// A rename counts even when its commit is filtered out.
	sel.KeepFiltered = true
	commits, err := RetrieveCommits(repo, sel)
	if err != nil {
		return nil, err
	}
	tips, err := startingPoints(repo, sel)
	if err != nil {
		return nil, err
	}
	exists, err := presentFiles(tips)
	if err != nil {
		return nil, err
	}

	return SummarizeFiles(commits, exists), nil
}

func cmdListFiles(flags []cli.Flag) *cli.Command {
	return &cli.Command{
		Name:      "files",
		Usage:     "list the most changed files",
		UsageText: "gitstats files <options>",
		Action: func(c context.Context, cmd *cli.Command) error {
			files, err := loadFiles(cmd)
			if err != nil {
				return err
			}
			SortFiles(files, normalize(cmd.String("sort-by")), cmd.String("sort"))
			PrintFiles(firstRows(files, cmd.Int("limit")))
			return nil
		},
		Flags: withFlags(flags,
			sortByFlag("commits", "name", "authors", "additions", "deletions"), limitFlag()),
	}
}

// withFlags adds the flags of one command to the common ones.
func withFlags(flags []cli.Flag, extra ...cli.Flag) []cli.Flag {
	all := append(slices.Clone(flags), extra...)
	sort.Sort(cli.FlagsByName(all))

	return all
}

// sortByFlag chooses the column a table is sorted on, the first one by default.
func sortByFlag(columns ...string) cli.Flag {
	choices := "'" + strings.Join(columns, "', '") + "'"

	return &cli.StringFlag{
		Name:  "sort-by",
		Usage: "column to sort on: " + choices,
		Value: columns[0],
		Validator: func(value string) error {
			if !slices.Contains(columns, normalize(value)) {
				return errors.New("must be one of " + choices)
			}
			return nil
		},
	}
}

func limitFlag() cli.Flag {
	return &cli.IntFlag{
		Name:    "limit",
		Usage:   "only show this many rows, 0 for all",
		Aliases: []string{"n"},
		Validator: func(value int) error {
			if value < 0 {
				return errors.New("must not be negative")
			}
			return nil
		},
	}
}

func normalize(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// firstRows keeps the first rows, all of them without a limit.
func firstRows[S ~[]E, E any](rows S, limit int) S {
	if limit > 0 && limit < len(rows) {
		return rows[:limit]
	}
	return rows
}

// printRows sorts, truncates and prints the rows as asked on the command line.
func printRows(cmd *cli.Command, statistics *Statistics, timeFormat string) {
	SortStats(statistics, normalize(cmd.String("sort-by")), cmd.String("sort"))
	statistics.Data = firstRows(statistics.Data, cmd.Int("limit"))
	PrintStatistics(statistics, timeFormat)
}

func cmdListCommits(flags []cli.Flag) *cli.Command {
	return &cli.Command{
		Name:      "commits",
		Usage:     "list all commits",
		UsageText: "gitstats commits <options>",
		Action: func(c context.Context, cmd *cli.Command) error {
			commits, err := loadCommits(cmd, true)
			if err != nil {
				return err
			}
			statistics := ProduceStats(commits)
			printRows(cmd, statistics, "2006-01-02 15:04:05")
			return nil
		},
		Flags: withFlags(flags,
			sortByFlag("date", "files", "additions", "deletions"), limitFlag()),
	}
}

func cmdByDay(flags []cli.Flag) *cli.Command {
	return &cli.Command{
		Name:      "day",
		Usage:     "aggregate git statistics by day",
		UsageText: "gitstats day <options>",
		Action: func(c context.Context, cmd *cli.Command) error {
			commits, err := loadCommits(cmd, true)
			if err != nil {
				return err
			}
			statistics := ProduceStats(commits)
			statistics = AggregByDay(statistics)
			printRows(cmd, statistics, "2006-01-02")
			return nil
		},
		Flags: withFlags(flags,
			sortByFlag("date", "commits", "files", "additions", "deletions"), limitFlag()),
	}
}

func cmdByAuthor(flags []cli.Flag) *cli.Command {
	return &cli.Command{
		Name:      "author",
		Usage:     "aggregate git statistics by author",
		UsageText: "gitstats author <options>",
		Action: func(c context.Context, cmd *cli.Command) error {
			commits, err := loadCommits(cmd, true)
			if err != nil {
				return err
			}
			statistics := ProduceStats(commits)
			statistics = AggregByAuthor(statistics)
			printRows(cmd, statistics, "2006-01-02")
			return nil
		},
		Flags: withFlags(flags,
			sortByFlag("name", "commits", "files", "additions", "deletions"), limitFlag()),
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
	return withFlags(flags, &cli.StringFlag{
		Name:    "metric",
		Usage:   "value of the cells: 'commits', 'additions' or 'deletions'",
		Aliases: []string{"m"},
		Value:   "commits",
		Validator: func(value string) error {
			_, _, err := heatMapMetric(value)
			return err
		},
	})
}

// heatMapData reads what a heatmap command shows.
func heatMapData(cmd *cli.Command) (*Statistics, func(*Statistic) string, error) {
	display, withStats, err := heatMapMetric(cmd.String("metric"))
	if err != nil {
		return nil, nil, err
	}
	commits, err := loadCommits(cmd, withStats)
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
			PrintTags(firstRows(tags, cmd.Int("limit")), "2006-01-02 15:04:05")
			return nil
		},
		Flags: withFlags(flags, limitFlag()),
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
