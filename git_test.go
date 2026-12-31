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
	check(t, err)
	wt, err := repo.Worktree()
	check(t, err)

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
	check(r.t, os.WriteFile(filepath.Join(r.dir, name), content, 0o600))
	_, err := r.wt.Add(name)
	check(r.t, err)

	hash, err := r.wt.Commit(name, &git.CommitOptions{Author: testSignature(), Parents: parents})
	check(r.t, err)

	return hash
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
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
	check(t, err)
	main := r.commit("main", 1, base)
	// The merge brings the 100 lines of the feature branch back.
	r.commit("feature", 100, main, feature)

	commits, err := RetrieveCommits(r.repo, "", nil, nil)
	check(t, err)

	if len(commits) != 4 {
		t.Errorf("got %d commits, want 4", len(commits))
	}
	if got := additions(commits); got != 102 {
		t.Errorf("got %d additions, want 102", got)
	}
}

func TestRetrieveTags(t *testing.T) {
	t.Parallel()

	r := newTestRepo(t)
	hash := r.commit("a", 1)
	_, err := r.repo.CreateTag("light", hash, nil)
	check(t, err)
	annotated := &git.CreateTagOptions{Tagger: testSignature(), Message: "release"}
	first, err := r.repo.CreateTag("annotated", hash, annotated)
	check(t, err)
	// A tag of a tag must be followed down to the commit.
	_, err = r.repo.CreateTag("nested", first.Hash(), annotated)
	check(t, err)
	// A tag of a tree has no commit to show and is skipped.
	commit, err := r.repo.CommitObject(hash)
	check(t, err)
	_, err = r.repo.CreateTag("tree", commit.TreeHash, nil)
	check(t, err)

	tags, err := retrieveTags(r.repo, "asc")
	check(t, err)

	got := map[string]string{}
	for _, tag := range tags {
		got[tag.Name] = tag.ID
	}
	for _, name := range []string{"light", "annotated", "nested"} {
		if got[name] != hash.String() {
			t.Errorf("tag %q: got hash %q, want %q", name, got[name], hash)
		}
	}
	if len(got) != 3 {
		t.Errorf("got %d tags, want 3", len(got))
	}
}

// The layout below is the one "git worktree add" produces.
func TestRepositoryLinkedWorktree(t *testing.T) {
	t.Parallel()

	r := newTestRepo(t)
	r.commit("a", 1)

	worktree := t.TempDir()
	admin := filepath.Join(r.dir, ".git", "worktrees", "wt")
	check(t, os.MkdirAll(admin, 0o750))
	files := map[string]string{
		filepath.Join(worktree, ".git"):   "gitdir: " + filepath.ToSlash(admin),
		filepath.Join(admin, "HEAD"):      "ref: refs/heads/master",
		filepath.Join(admin, "commondir"): "../..",
		filepath.Join(admin, "gitdir"):    filepath.ToSlash(filepath.Join(worktree, ".git")),
	}
	for name, content := range files {
		check(t, os.WriteFile(name, []byte(content+"\n"), 0o600))
	}

	repo, err := Repository(worktree, "")
	check(t, err)
	commits, err := RetrieveCommits(repo, "", nil, nil)
	check(t, err)

	if len(commits) != 1 {
		t.Errorf("got %d commits, want 1", len(commits))
	}
}

func TestRetrieveCommitsShallowClone(t *testing.T) {
	t.Parallel()

	r := newTestRepo(t)
	first := r.commit("a", 1)
	second := r.commit("b", 1)
	r.commit("c", 1)

	// Cut the history below the second commit, as "git clone --depth 2" does.
	check(t, r.repo.Storer.SetShallow([]plumbing.Hash{second}))
	id := first.String()
	check(t, os.Remove(filepath.Join(r.dir, ".git", "objects", id[:2], id[2:])))
	repo, err := Repository(r.dir, "")
	check(t, err)

	commits, err := RetrieveCommits(repo, "", nil, nil)
	check(t, err)

	if len(commits) != 2 {
		t.Errorf("got %d commits, want 2", len(commits))
	}
	// The changes of the boundary commit are unknown: only "c" is counted.
	if got := additions(commits); got != 1 {
		t.Errorf("got %d additions, want 1", got)
	}
}
