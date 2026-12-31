package main

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"time"
)

var (
	excludePaths = [...]string{
		"bin",
		"node_modules",
		"build",
		"dist",
		"tmp",
		"vendor",
		"__pycache__",
	}
)

// IsInExcludePaths tells whether the file at path lies in an excluded directory.
// The name of the file itself does not matter.
func IsInExcludePaths(path string) bool {
	parts := strings.Split(path, "/")
	directories := parts[:len(parts)-1]
	for _, excludePath := range excludePaths {
		if slices.Contains(directories, excludePath) {
			return true
		}
	}
	return false
}

// Add accumulates the counts of other.
func (s *Statistic) Add(other *Statistic) {
	s.Commits += other.Commits
	s.ModifiedFiles += other.ModifiedFiles
	s.Additions += other.Additions
	s.Deletions += other.Deletions
}

// entry returns the statistic of key, creating it from initial when absent.
func entry[K comparable](totals map[K]*Statistic, key K, initial *Statistic) *Statistic {
	if s, ok := totals[key]; ok {
		return s
	}
	totals[key] = initial
	return initial
}

func ProduceStats(commits Commits) *Statistics {
	statistics := Statistics{
		HasWhen:    true,
		HasWho:     true,
		HasEmail:   true,
		HasID:      true,
		HasMessage: true,
		LocalTime:  true,
		Data:       []*Statistic{},
	}

	for _, c := range commits {
		var nbModifiedFiles, additions, deletions int64
		for _, stat := range c.FileStats {
			_, filename := splitRename(stat.Name)
			if !IsInExcludePaths(filename) {
				nbModifiedFiles++
				additions += int64(stat.Addition)
				deletions += int64(stat.Deletion)
			}
		}

		statistics.Data = append(statistics.Data, &Statistic{
			When:          c.When,
			Who:           c.Who,
			Email:         c.Email,
			ID:            c.ID,
			Message:       c.Message,
			Commits:       1,
			ModifiedFiles: nbModifiedFiles,
			Additions:     additions,
			Deletions:     deletions,
		})
	}

	sort.Slice(statistics.Data, func(i, j int) bool {
		return (statistics.Data[i].When.UnixNano() < statistics.Data[j].When.UnixNano())
	})

	return &statistics
}

func AggregByDay(statistics *Statistics) *Statistics {
	aggreg := map[time.Time]*Statistic{}
	// The data is ordered by instant, which across time zones is not the order
	// of the dates: look for the first and last days.
	var minimum, maximum time.Time

	for _, s := range statistics.Data {
		day := truncateToDay(s.When)
		if minimum.IsZero() || day.Before(minimum) {
			minimum = day
		}
		if day.After(maximum) {
			maximum = day
		}
		entry(aggreg, day, &Statistic{When: day}).Add(s)
	}
	// Days without any commit are listed too.
	for day := minimum; day.Before(maximum); day = day.AddDate(0, 0, 1) {
		entry(aggreg, day, &Statistic{When: day})
	}

	// LocalTime stays false: these are dates, which a zone change would shift.
	results := Statistics{
		HasWhen:    true,
		HasWho:     false,
		HasEmail:   false,
		HasID:      false,
		HasMessage: false,
		Data:       []*Statistic{},
	}
	for _, s := range aggreg {
		results.Data = append(results.Data, s)
	}
	sort.Slice(results.Data, func(i, j int) bool {
		return (results.Data[i].When.UnixNano() < results.Data[j].When.UnixNano())
	})
	return &results
}

func AggregByAuthor(statistics *Statistics) *Statistics {
	aggreg := map[string]*Statistic{}

	for _, s := range statistics.Data {
		initial := &Statistic{When: time.Unix(0, 0), Who: s.Who, Email: s.Email}
		entry(aggreg, Capitalize(s.Who), initial).Add(s)
	}

	results := Statistics{
		HasWhen:    false,
		HasWho:     true,
		HasEmail:   true,
		HasID:      false,
		HasMessage: false,
		Data:       []*Statistic{},
	}
	for _, s := range aggreg {
		results.Data = append(results.Data, s)
	}
	sort.Slice(results.Data, func(i, j int) bool {
		return strings.Compare(results.Data[i].Who, results.Data[j].Who) < 0
	})
	return &results
}

func HeatMapDayHour(statistics *Statistics) map[time.Weekday]map[int]*Statistic {
	aggreg := map[time.Weekday]map[int]*Statistic{}
	for i := time.Sunday; i <= time.Saturday; i++ {
		aggreg[i] = map[int]*Statistic{}
		for j := range 24 {
			aggreg[i][j] = &Statistic{When: time.Unix(0, 0)}
		}
	}

	for _, s := range statistics.Data {
		aggreg[s.When.Weekday()][s.When.Hour()].Add(s)
	}
	return aggreg
}

func HeatMapMonthDay(statistics *Statistics) map[time.Month]map[time.Weekday]*Statistic {
	aggreg := map[time.Month]map[time.Weekday]*Statistic{}
	for i := time.January; i <= time.December; i++ {
		aggreg[i] = map[time.Weekday]*Statistic{}
		for j := time.Sunday; j <= time.Saturday; j++ {
			aggreg[i][j] = &Statistic{When: time.Unix(0, 0)}
		}
	}

	for _, s := range statistics.Data {
		aggreg[s.When.Month()][s.When.Weekday()].Add(s)
	}
	return aggreg
}

// compareColumn compares two rows on a column, the date by default.
func compareColumn(column string) func(a, b *Statistic) int {
	return func(a, b *Statistic) int {
		switch column {
		case "name":
			return strings.Compare(a.Who, b.Who)
		case "commits":
			return cmp.Compare(a.Commits, b.Commits)
		case "files":
			return cmp.Compare(a.ModifiedFiles, b.ModifiedFiles)
		case "additions":
			return cmp.Compare(a.Additions, b.Additions)
		case "deletions":
			return cmp.Compare(a.Deletions, b.Deletions)
		default:
			return a.When.Compare(b.When)
		}
	}
}

// inOrder reverses a comparison when the rows go from the largest, which counts
// do unless a direction says otherwise.
func inOrder[E any](compare func(a, b E) int, count bool, direction string) func(a, b E) int {
	descending := count
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "asc":
		descending = false
	case "desc":
		descending = true
	}
	if !descending {
		return compare
	}

	return func(a, b E) int {
		return compare(b, a)
	}
}

// SortStats orders the rows on a column: "date", "name", "commits", "files",
// "additions" or "deletions". Without a direction, counts go from the largest and
// the other columns from the smallest. Equal rows keep their order.
func SortStats(statistics *Statistics, column, direction string) {
	count := column != "date" && column != "name"
	slices.SortStableFunc(statistics.Data, inOrder(compareColumn(column), count, direction))
}
