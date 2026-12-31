package main

import (
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// checkout switches to a branch, creating it from the current commit if asked.
func (r *testRepo) checkout(branch string, create bool) {
	r.t.Helper()

	require.NoError(r.t, r.wt.Checkout(&git.CheckoutOptions{
		Branch: plumbing.NewBranchReferenceName(branch),
		Create: create,
	}))
}

// newBranchedRepo builds a history whose commits are each reachable in one way:
// "master" and "feature" from local branches, "remote" from a branch of origin
// only and "tagged" from a tag only. "base" is common to all of them.
func newBranchedRepo(t *testing.T) *testRepo {
	t.Helper()

	r := newTestRepo(t)
	r.commit("base", 1)

	r.checkout("feature", true)
	r.commit("feature", 1)

	r.checkout("master", false)
	r.checkout("to-push", true)
	remote := r.commit("remote", 1)

	r.checkout("master", false)
	r.checkout("to-tag", true)
	tagged := r.commit("tagged", 1)

	r.checkout("master", false)
	r.commit("master", 1)

	storer := r.repo.Storer
	require.NoError(t, storer.SetReference(
		plumbing.NewHashReference(plumbing.NewRemoteReferenceName("origin", "dev"), remote)))
	_, err := r.repo.CreateTag("v1", tagged,
		&git.CreateTagOptions{Tagger: testSignature(), Message: "v1"})
	require.NoError(t, err)
	require.NoError(t, storer.RemoveReference(plumbing.NewBranchReferenceName("to-push")))
	require.NoError(t, storer.RemoveReference(plumbing.NewBranchReferenceName("to-tag")))

	return r
}

func messages(commits Commits) []string {
	result := []string{}
	for _, c := range commits {
		result = append(result, c.Message)
	}
	return result
}

func TestRetrieveCommitsFromSelectedHistory(t *testing.T) {
	t.Parallel()

	r := newBranchedRepo(t)

	for _, test := range []struct {
		selection Selection
		want      []string
	}{
		{Selection{}, []string{"base", "master"}},
		{Selection{Branch: "feature"}, []string{"base", "feature"}},
		{Selection{Branch: "origin/dev"}, []string{"base", "remote"}},
		// As after a clone, a branch of origin can be named without it.
		{Selection{Branch: "dev"}, []string{"base", "remote"}},
		{Selection{Branch: "v1"}, []string{"base", "tagged"}},
		// Each commit is listed once.
		{Selection{All: true}, []string{"base", "master", "feature", "remote", "tagged"}},
	} {
		commits, err := RetrieveCommits(r.repo, test.selection)

		require.NoError(t, err, "%+v", test.selection)
		assert.ElementsMatch(t, test.want, messages(commits), "%+v", test.selection)
	}
}

func TestRetrieveCommitsRejectsSelection(t *testing.T) {
	t.Parallel()

	r := newBranchedRepo(t)

	_, err := RetrieveCommits(r.repo, Selection{Branch: "nowhere"})
	require.ErrorContains(t, err, "unknown branch 'nowhere'")

	_, err = RetrieveCommits(r.repo, Selection{Branch: "feature", All: true})
	require.ErrorContains(t, err, "cannot be used together")

	_, err = RetrieveCommits(newTestRepo(t).repo, Selection{All: true})
	require.ErrorContains(t, err, "no commit")
}

func TestBranchAndAllFlags(t *testing.T) {
	t.Parallel()

	r := newBranchedRepo(t)

	for _, command := range []string{"commits", "day", "author", "hm-day", "hm-month"} {
		err := runApp(t, command, "--path", r.dir, "--branch", "feature", "--all")

		require.ErrorContains(t, err, "cannot be used together", command)
	}
}
