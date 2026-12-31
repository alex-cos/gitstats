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

// Selection chooses the commits to analyse.
type Selection struct {
	// Author keeps the commits of this lower case name only, if not empty.
	Author string
	// Branch is the branch, tag or commit whose history is read instead of the
	// one of HEAD.
	Branch string
	// All reads the history of every branch and tag.
	All   bool
	Since *time.Time
	Until *time.Time
	// WithStats computes the file statistics, by far the slowest part. Without
	// it, FileStats is left empty.
	WithStats bool
	// KeepFiltered also lists the commits failing the filters, marked as such.
	KeepFiltered bool
}

// includes tells whether a commit of the history passes the filters.
func (sel Selection) includes(c *object.Commit) bool {
	if sel.Since != nil && c.Committer.When.Before(*sel.Since) {
		return false
	}
	if sel.Until != nil && c.Committer.When.After(*sel.Until) {
		return false
	}

	return sel.Author == "" || sel.Author == strings.ToLower(c.Author.Name)
}

// RetrieveCommits lists the selected commits, oldest first.
func RetrieveCommits(repo *git.Repository, sel Selection) (Commits, error) {
	tips, err := startingPoints(repo, sel)
	if err != nil {
		return nil, err
	}
	missing, err := missingParents(repo)
	if err != nil {
		return nil, err
	}

	commits := Commits{}
	incomplete := false
	// Shared by the walks, so that common history is read and listed once.
	seen := map[plumbing.Hash]bool{}
	collect := func(c *object.Commit) error {
		seen[c.Hash] = true
		included := sel.includes(c)
		if !included && !sel.KeepFiltered {
			return nil
		}
		var stats FileStats
		if sel.WithStats {
			computed, known, err := fileStats(c, missing)
			if err != nil {
				return err
			}
			stats = computed
			incomplete = incomplete || !known
		}
		commits = append(commits, &Commit{
			When:      c.Author.When,
			Who:       strings.ToLower(c.Author.Name),
			Email:     strings.ToLower(c.Author.Email),
			ID:        c.ID().String(),
			Message:   c.Message,
			FileStats: stats,
			Filtered:  !included,
		})
		return nil
	}
	for _, tip := range tips {
		// Unlike repo.Log, this walk copes with the absent parents of a shallow
		// clone.
		err = object.NewCommitPreorderIter(tip, seen, missing).ForEach(collect)
		if err != nil {
			return nil, err
		}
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

// startingPoints lists the commits the history is walked from.
func startingPoints(repo *git.Repository, sel Selection) ([]*object.Commit, error) {
	switch {
	case sel.All && sel.Branch != "":
		return nil, errors.New("--branch and --all cannot be used together")
	case sel.All:
		return allTips(repo)
	case sel.Branch != "":
		commit, err := revisionCommit(repo, sel.Branch)
		if err != nil {
			return nil, err
		}
		return []*object.Commit{commit}, nil
	}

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

	return []*object.Commit{head}, nil
}

// revisionCommit finds the commit of a branch, tag or commit name. A branch that
// only exists on origin, as most do after a clone, can be named without it.
func revisionCommit(repo *git.Repository, name string) (*object.Commit, error) {
	hash, err := repo.ResolveRevision(plumbing.Revision(name))
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		hash, err = repo.ResolveRevision(plumbing.Revision("origin/" + name))
	}
	if err != nil {
		return nil, fmt.Errorf("unknown branch '%s': %w", name, err)
	}

	return repo.CommitObject(*hash)
}

// allTips lists the commits of HEAD, of the local and remote branches and of the
// tags.
func allTips(repo *git.Repository) ([]*object.Commit, error) {
	hashes := []plumbing.Hash{}
	head, err := repo.Head()
	switch {
	case err == nil:
		hashes = append(hashes, head.Hash())
	case !errors.Is(err, plumbing.ErrReferenceNotFound):
		return nil, err
	}

	refs, err := repo.References()
	if err != nil {
		return nil, err
	}
	err = refs.ForEach(func(ref *plumbing.Reference) error {
		name := ref.Name()
		// Symbolic references, such as origin/HEAD, only repeat another one.
		if ref.Type() == plumbing.HashReference &&
			(name.IsBranch() || name.IsRemote() || name.IsTag()) {
			hashes = append(hashes, ref.Hash())
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	tips := []*object.Commit{}
	for _, hash := range hashes {
		commit, found, err := taggedCommit(repo, hash)
		if err != nil {
			return nil, err
		}
		if found {
			tips = append(tips, commit)
		}
	}
	if len(tips) == 0 {
		return nil, errors.New("the repository has no commit")
	}

	return tips, nil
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
