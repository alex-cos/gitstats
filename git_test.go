package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testRepo struct {
	t    *testing.T
	dir  string
	repo *git.Repository
	wt   *git.Worktree
}

func newTestRepo(t *testing.T) *testRepo {
	t.Helper()

	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	require.NoError(t, err)
	wt, err := repo.Worktree()
	require.NoError(t, err)

	return &testRepo{t: t, dir: dir, repo: repo, wt: wt}
}

func testSignature() *object.Signature {
	return &object.Signature{
		Name:  "Test",
		Email: "test@example.test",
		When:  time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC),
	}
}

// commit writes a file of the given number of lines and commits it. Without
// explicit parents, the commit follows the current HEAD.
func (r *testRepo) commit(name string, lines int, parents ...plumbing.Hash) plumbing.Hash {
	r.t.Helper()

	content := []byte(strings.Repeat("line\n", lines))
	require.NoError(r.t, os.WriteFile(filepath.Join(r.dir, name), content, 0o600))
	_, err := r.wt.Add(name)
	require.NoError(r.t, err)

	hash, err := r.wt.Commit(name, &git.CommitOptions{Author: testSignature(), Parents: parents})
	require.NoError(r.t, err)

	return hash
}

// removeObject deletes an object from the repository, so that reading it fails.
func (r *testRepo) removeObject(hash plumbing.Hash) {
	r.t.Helper()

	id := hash.String()
	require.NoError(r.t, os.Remove(filepath.Join(r.dir, ".git", "objects", id[:2], id[2:])))
}

func additions(commits Commits) int {
	total := 0
	for _, c := range commits {
		for _, f := range c.FileStats {
			total += f.Addition
		}
	}
	return total
}

func TestRetrieveCommitsDoesNotCountMergeChanges(t *testing.T) {
	t.Parallel()

	r := newTestRepo(t)
	base := r.commit("base", 1)
	feature := r.commit("feature", 100)
	_, err := r.wt.Remove("feature")
	require.NoError(t, err)
	main := r.commit("main", 1, base)
	// The merge brings the 100 lines of the feature branch back.
	r.commit("feature", 100, main, feature)

	commits, err := RetrieveCommits(r.repo, Selection{WithStats: true})
	require.NoError(t, err)

	assert.Len(t, commits, 4)
	assert.Equal(t, 102, additions(commits))
}

// A missing file content makes computing the statistics of its commit fail,
// which shows whether they were computed.
func TestRetrieveCommitsSkipsUnusedStats(t *testing.T) {
	t.Parallel()

	r := newTestRepo(t)
	r.commit("a", 1)
	other := testSignature()
	other.Name = "Other"
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, "b"), []byte("other\n"), 0o600))
	blob, err := r.wt.Add("b")
	require.NoError(t, err)
	_, err = r.wt.Commit("b", &git.CommitOptions{Author: other})
	require.NoError(t, err)
	r.removeObject(blob)
	repo, err := Repository(r.dir, "")
	require.NoError(t, err)

	commits, err := RetrieveCommits(repo, Selection{})
	require.NoError(t, err, "without statistics")
	assert.Len(t, commits, 2)

	commits, err = RetrieveCommits(repo, Selection{Author: "test", WithStats: true})
	require.NoError(t, err, "for one author")
	assert.Equal(t, 1, additions(commits))
}

func TestRetrieveTags(t *testing.T) {
	t.Parallel()

	r := newTestRepo(t)
	hash := r.commit("a", 1)
	_, err := r.repo.CreateTag("light", hash, nil)
	require.NoError(t, err)
	annotated := &git.CreateTagOptions{Tagger: testSignature(), Message: "release"}
	first, err := r.repo.CreateTag("annotated", hash, annotated)
	require.NoError(t, err)
	// A tag of a tag must be followed down to the commit.
	_, err = r.repo.CreateTag("nested", first.Hash(), annotated)
	require.NoError(t, err)
	// A tag of a tree has no commit to show and is skipped.
	commit, err := r.repo.CommitObject(hash)
	require.NoError(t, err)
	_, err = r.repo.CreateTag("tree", commit.TreeHash, nil)
	require.NoError(t, err)

	tags, err := retrieveTags(r.repo, "asc")
	require.NoError(t, err)

	got := map[string]string{}
	for _, tag := range tags {
		got[tag.Name] = tag.ID
	}
	assert.Equal(t, map[string]string{
		"light":     hash.String(),
		"annotated": hash.String(),
		"nested":    hash.String(),
	}, got)
}

// The layout below is the one "git worktree add" produces.
func TestRepositoryLinkedWorktree(t *testing.T) {
	t.Parallel()

	r := newTestRepo(t)
	r.commit("a", 1)

	worktree := t.TempDir()
	admin := filepath.Join(r.dir, ".git", "worktrees", "wt")
	require.NoError(t, os.MkdirAll(admin, 0o750))
	files := map[string]string{
		filepath.Join(worktree, ".git"):   "gitdir: " + filepath.ToSlash(admin),
		filepath.Join(admin, "HEAD"):      "ref: refs/heads/master",
		filepath.Join(admin, "commondir"): "../..",
		filepath.Join(admin, "gitdir"):    filepath.ToSlash(filepath.Join(worktree, ".git")),
	}
	for name, content := range files {
		require.NoError(t, os.WriteFile(name, []byte(content+"\n"), 0o600))
	}

	repo, err := Repository(worktree, "")
	require.NoError(t, err)
	commits, err := RetrieveCommits(repo, Selection{WithStats: true})
	require.NoError(t, err)

	assert.Len(t, commits, 1)
}

func TestRetrieveCommitsShallowClone(t *testing.T) {
	t.Parallel()

	r := newTestRepo(t)
	first := r.commit("a", 1)
	second := r.commit("b", 1)
	r.commit("c", 1)

	// Cut the history below the second commit, as "git clone --depth 2" does.
	require.NoError(t, r.repo.Storer.SetShallow([]plumbing.Hash{second}))
	r.removeObject(first)
	repo, err := Repository(r.dir, "")
	require.NoError(t, err)

	commits, err := RetrieveCommits(repo, Selection{WithStats: true})
	require.NoError(t, err)

	assert.Len(t, commits, 2)
	// The changes of the boundary commit are unknown: only "c" is counted.
	assert.Equal(t, 1, additions(commits))
}
