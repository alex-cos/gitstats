package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/memory"
)

func localRepo(path string) (*git.Repository, error) {
	return git.PlainOpenWithOptions(path, &git.PlainOpenOptions{
		DetectDotGit: true,
		// A linked worktree keeps its objects and refs in the main repository.
		EnableDotGitCommonDir: true,
	})
}

func remoteRepo(url string) (*git.Repository, error) {
	repo, err := git.Clone(memory.NewStorage(), nil, &git.CloneOptions{
		URL: url,
	})
	if err != nil {
		return nil, err
	}
	return repo, nil
}

// Repository opens the repository at path, or clones the one at url. Without
// either, it opens the one of the current directory.
func Repository(path, url string) (*git.Repository, error) {
	if path != "" && url != "" {
		return nil, errors.New("--path and --url cannot be used together")
	}
	if url != "" {
		repo, err := remoteRepo(url)
		if err != nil {
			return nil, fmt.Errorf("cannot clone the repository: %w", err)
		}
		return repo, nil
	}
	if path == "" {
		path = "."
	}
	repo, err := localRepo(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open repository '%s': %w", path, err)
	}
	return repo, nil
}

// RetrieveCommits lists the history of HEAD. Computing the file statistics is by
// far the slowest part: without withStats, FileStats is left empty.
func RetrieveCommits(
	repo *git.Repository,
	author string,
	since, until *time.Time,
	withStats bool,
) (Commits, error) {
	ref, err := repo.Head()
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return nil, fmt.Errorf("the repository has no commit on its current branch: %w", err)
	}
	if err != nil {
		return nil, err
	}

	head, err := repo.CommitObject(ref.Hash())
	if err != nil {
		return nil, err
	}
	missing, err := missingParents(repo)
	if err != nil {
		return nil, err
	}

	// Same walk as repo.Log, which fails on the absent parents of a shallow clone.
	cIter := object.NewCommitPreorderIter(head, nil, missing)
	if since != nil || until != nil {
		cIter = object.NewCommitLimitIterFromIter(cIter, object.LogLimitOptions{Since: since, Until: until})
	}

	commits := Commits{}
	incomplete := false
	err = cIter.ForEach(func(c *object.Commit) error {
		authorName := strings.ToLower(c.Author.Name)
		if author != "" && author != authorName {
			return nil
		}
		var stats FileStats
		if withStats {
			computed, known, err := fileStats(c, missing)
			if err != nil {
				return err
			}
			stats = computed
			incomplete = incomplete || !known
		}
		commits = append(commits, &Commit{
			When:      c.Author.When,
			Who:       authorName,
			Email:     strings.ToLower(c.Author.Email),
			ID:        c.ID().String(),
			Message:   c.Message,
			FileStats: stats,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(commits, func(i, j int) bool {
		return (commits[i].When.UnixNano() < commits[j].When.UnixNano())
	})

	if incomplete {
		fmt.Fprintln(os.Stderr,
			"warning: shallow clone, the changes of its oldest commits are not counted")
	}

	return commits, nil
}

// missingParents lists the parents a shallow clone does not hold.
func missingParents(repo *git.Repository) ([]plumbing.Hash, error) {
	shallows, err := repo.Storer.Shallow()
	if err != nil {
		return nil, err
	}

	missing := []plumbing.Hash{}
	for _, hash := range shallows {
		commit, err := repo.CommitObject(hash)
		if errors.Is(err, plumbing.ErrObjectNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, parent := range commit.ParentHashes {
			_, err := repo.CommitObject(parent)
			if errors.Is(err, plumbing.ErrObjectNotFound) {
				missing = append(missing, parent)
			} else if err != nil {
				return nil, err
			}
		}
	}

	return missing, nil
}

// fileStats returns the changes a commit introduces. As with "git log --stat", a
// merge has none of its own. known is false when the parent needed to compute
// them is missing.
func fileStats(c *object.Commit, missing []plumbing.Hash) (FileStats, bool, error) {
	if c.NumParents() > 1 {
		return FileStats{}, true, nil
	}
	if c.NumParents() == 1 && slices.Contains(missing, c.ParentHashes[0]) {
		return FileStats{}, false, nil
	}

	fs, err := c.Stats()
	if err != nil {
		return nil, false, err
	}
	stats := make(FileStats, 0, len(fs))
	for _, s := range fs {
		stats = append(stats, FileStat{
			Name:     s.Name,
			Addition: s.Addition,
			Deletion: s.Deletion,
		})
	}

	return stats, true, nil
}

// taggedCommit follows annotated tags, possibly nested, down to their commit. It
// reports false when there is none: a tag of a tree or of a file, or a commit
// absent from a shallow clone.
func taggedCommit(repo *git.Repository, hash plumbing.Hash) (*object.Commit, bool, error) {
	for {
		tag, err := repo.TagObject(hash)
		if errors.Is(err, plumbing.ErrObjectNotFound) {
			break
		}
		if err != nil {
			return nil, false, err
		}
		hash = tag.Target
	}

	commit, err := repo.CommitObject(hash)
	if errors.Is(err, plumbing.ErrObjectNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}

	return commit, true, nil
}

func retrieveTags(repo *git.Repository, direction string) (Tags, error) {
	tagrefs, err := repo.Tags()
	if err != nil {
		return nil, err
	}

	tags := Tags{}
	err = tagrefs.ForEach(func(ref *plumbing.Reference) error {
		commit, found, err := taggedCommit(repo, ref.Hash())
		if err != nil || !found {
			return err
		}
		tags = append(tags, &Tag{
			Name:   strings.ReplaceAll(ref.Name().String(), "refs/tags/", ""),
			ID:     commit.Hash.String(),
			Author: strings.ToLower(commit.Author.Name),
			When:   commit.Author.When,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	dir := strings.ToLower(strings.TrimSpace(direction))
	sort.Slice(tags, func(i, j int) bool {
		if dir == "desc" {
			return (tags[i].When.UnixNano() > tags[j].When.UnixNano())
		}
		return (tags[i].When.UnixNano() < tags[j].When.UnixNano())
	})

	return tags, nil
}
