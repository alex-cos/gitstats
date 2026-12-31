// nolint:forbidigo,exhaustivestruct
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/urfave/cli/v3"
)

var (
	version   = "unknown"
	buildDate = "unknown"
)

// validateSort accepts the values SortStats and retrieveTags understand.
func validateSort(value string) error {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "asc", "desc":
		return nil
	default:
		return errors.New("must be 'asc' or 'desc'")
	}
}

// newApp builds the command line interface.
func newApp() *cli.Command {
	appcmd := &cli.Command{
		Name:        "gitstats",
		Usage:       "Produces statistics for git repository",
		UsageText:   "gitstats <command> [options]",
		Description: "Build: " + buildDate,
		Version:     version,
		CommandNotFound: func(c context.Context, cmd *cli.Command, name string) {
			fmt.Fprintf(os.Stderr, "Error. Unknown command: '%s'\n\n", name)
			cli.ShowAppHelpAndExit(cmd, 1)
		},
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:      "path",
				Usage:     "path to a local git repository (default: current directory)",
				Aliases:   []string{"p"},
				Required:  false,
				TakesFile: true,
			},
			&cli.StringFlag{
				Name:     "url",
				Usage:    "URL of a remote git repository to clone (not with --path)",
				Aliases:  []string{"u"},
				Required: false,
			},
			&cli.StringFlag{
				Name:     "author",
				Usage:    "only count the commits of this author name, ignoring case",
				Aliases:  []string{"a"},
				Required: false,
			},
			&cli.StringFlag{
				Name:    "branch",
				Usage:   "read the history of this branch, tag or commit (not used by tags)",
				Aliases: []string{"b"},
			},
			&cli.BoolFlag{
				Name:  "all",
				Usage: "read the history of every branch and tag (not with --branch; not used by tags)",
			},
			&cli.TimestampFlag{
				Name:     "since",
				Usage:    "only count the commits from this day on (YYYY-MM-DD)",
				Aliases:  []string{"after"},
				Required: false,
				Config: cli.TimestampConfig{
					Layouts: []string{"2006-01-02", "2006/01/02"},
				},
			},
			&cli.TimestampFlag{
				Name:     "until",
				Usage:    "only count the commits up to this day, included (YYYY-MM-DD)",
				Aliases:  []string{"before"},
				Required: false,
				Config: cli.TimestampConfig{
					Layouts: []string{"2006-01-02", "2006/01/02"},
				},
			},
			&cli.StringFlag{
				Name:      "sort",
				Usage:     "sort order: 'asc' or 'desc' (default: desc on counts, asc otherwise)",
				Aliases:   []string{"s"},
				Required:  false,
				Validator: validateSort,
			},
		},
	}

	appcmd.Commands = []*cli.Command{
		cmdListCommits(appcmd.Flags),
		cmdByDay(appcmd.Flags),
		cmdByAuthor(appcmd.Flags),
		cmdHeatMapDayHour(appcmd.Flags),
		cmdHeatMapMonthDay(appcmd.Flags),
		cmdListTags(appcmd.Flags),
		cmdListFiles(appcmd.Flags),
	}

	sort.Sort(cli.FlagsByName(appcmd.Flags))
	sort.Slice(appcmd.Commands, func(i, j int) bool {
		return appcmd.Commands[i].Name < appcmd.Commands[j].Name
	})

	return appcmd
}

// parseCLI parses command lines arguments and runs the requested command.
func parseCLI() error {
	cli.VersionPrinter = func(cmd *cli.Command) {
		fmt.Fprintln(os.Stdout, "Version:\t", cmd.Version)
		fmt.Fprintln(os.Stdout, "Build Date:\t", buildDate)
	}

	if err := newApp().Run(context.Background(), os.Args); err != nil {
		return fmt.Errorf("gitstats: %w", err)
	}

	return nil
}
