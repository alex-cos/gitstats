package main

import (
	"cmp"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5/plumbing/object"
)

// FileSummary totals the changes made to one file.
type FileSummary struct {
	Name      string
	Commits   int64
	Authors   int64
	Additions int64
	Deletions int64
}

// splitRename returns the paths of a file before and after a change, which only
// differ for a rename, written "old => new".
func splitRename(name string) (string, string) {
	if from, to, renamed := strings.Cut(name, " => "); renamed {
		return from, to
	}
	return name, name
}

// currentName follows the renames of a file until a name that still exists. It
// reports false for a deleted file.
func currentName(
	name string,
	renames map[string][]string,
	exists func(string) bool,
) (string, bool) {
	queue := []string{name}
	visited := map[string]bool{name: true}
	for i := 0; i < len(queue); i++ {
		if exists(queue[i]) {
			return queue[i], true
		}
		for _, next := range renames[queue[i]] {
			if !visited[next] {
				visited[next] = true
				queue = append(queue, next)
			}
		}
	}

	return "", false
}

// renamesOf lists the new names each file was given.
func renamesOf(commits Commits) map[string][]string {
	renames := map[string][]string{}
	for _, c := range commits {
		for _, stat := range c.FileStats {
			if from, to := splitRename(stat.Name); from != to {
				renames[from] = append(renames[from], to)
			}
		}
	}
	// The commits come in no guaranteed order: keep the result stable.
	for _, names := range renames {
		slices.Sort(names)
	}

	return renames
}

// SummarizeFiles totals the changes of each file that still exists, ordered by
// name. Filtered commits are not counted, but their renames are followed.
func SummarizeFiles(commits Commits, exists func(string) bool) []*FileSummary {
	renames := renamesOf(commits)
	summaries := map[string]*FileSummary{}
	authors := map[string]map[string]bool{}

	for _, c := range commits {
		if c.Filtered {
			continue
		}
		counted := map[string]bool{}
		for _, stat := range c.FileStats {
			_, path := splitRename(stat.Name)
			name, found := currentName(path, renames, exists)
			if !found || IsInExcludePaths(name) {
				continue
			}
			if summaries[name] == nil {
				summaries[name] = &FileSummary{Name: name}
				authors[name] = map[string]bool{}
			}
			summaries[name].Additions += int64(stat.Addition)
			summaries[name].Deletions += int64(stat.Deletion)
			if !counted[name] {
				counted[name] = true
				summaries[name].Commits++
			}
			authors[name][c.Who] = true
		}
	}

	files := make([]*FileSummary, 0, len(summaries))
	for name, summary := range summaries {
		summary.Authors = int64(len(authors[name]))
		files = append(files, summary)
	}
	slices.SortFunc(files, func(a, b *FileSummary) int {
		return strings.Compare(a.Name, b.Name)
	})

	return files
}

// SortFiles orders the files on a column: "name", "commits", "authors",
// "additions" or "deletions", with the same directions as SortStats.
func SortFiles(files []*FileSummary, column, direction string) {
	compare := func(a, b *FileSummary) int {
		switch column {
		case "commits":
			return cmp.Compare(a.Commits, b.Commits)
		case "authors":
			return cmp.Compare(a.Authors, b.Authors)
		case "additions":
			return cmp.Compare(a.Additions, b.Additions)
		case "deletions":
			return cmp.Compare(a.Deletions, b.Deletions)
		default:
			return strings.Compare(a.Name, b.Name)
		}
	}
	slices.SortStableFunc(files, inOrder(compare, column != "name", direction))
}

// presentFiles tells whether a file is in one of the given commits.
func presentFiles(commits []*object.Commit) (func(string) bool, error) {
	trees := make([]*object.Tree, 0, len(commits))
	for _, commit := range commits {
		tree, err := commit.Tree()
		if err != nil {
			return nil, err
		}
		trees = append(trees, tree)
	}

	return func(path string) bool {
		return slices.ContainsFunc(trees, func(tree *object.Tree) bool {
			entry, err := tree.FindEntry(path)
			return err == nil && entry.Mode.IsFile()
		})
	}, nil
}
