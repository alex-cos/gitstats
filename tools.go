package main

import (
	"strings"
	"time"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

var caser = cases.Title(language.AmericanEnglish)

// truncateToDay returns the calendar date of t in its own time zone, as midnight
// UTC so that equal dates compare equal whatever zone they come from.
func truncateToDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func Capitalize(s string) string {
	return caser.String(strings.ToLower(strings.Trim(strings.ReplaceAll(s, "_", " "), " ")))
}
