package gitrepo

// nogit.go — what folio does with a repository when git is not installed:
// it clones one with go-git, a Git written in Go, so that a user who has
// never installed git can still sign in to a host and load a book from
// it. The clone is an ordinary one, which git, once installed, takes over
// as it is.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
)

// cloneNoGit is Clone without git. Its output is go-git's progress, and
// the reason it failed, so that AuthFailed and NetworkFailed read it as
// they read git's. A clone that fails leaves nothing behind.
func cloneNoGit(url, dest, branch, proxy string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), CloneTimeout)
	defer cancel()
	var out bytes.Buffer
	opts := &gogit.CloneOptions{
		URL:          url,
		Progress:     &out,
		ProxyOptions: transport.ProxyOptions{URL: proxy},
	}
	if t := token(Origin(url)); t != "" {
		// The same credentials authEnv hands git: GitHub, Azure DevOps
		// and GitLab all take a token as the password of any user.
		opts.Auth = &githttp.BasicAuth{Username: "x-access-token", Password: t}
	}
	if branch != "" {
		opts.ReferenceName = plumbing.NewBranchReferenceName(branch)
		opts.SingleBranch = false
	}
	_, err := gogit.PlainCloneContext(ctx, dest, false, opts)
	if err != nil {
		os.RemoveAll(dest)
		if ctx.Err() != nil {
			err = fmt.Errorf("the clone timed out after %s", CloneTimeout)
		}
		fmt.Fprintln(&out, err)
	}
	return out.String(), err
}

// token is the token for origin, "" for none.
func token(origin string) string {
	tokens.Lock()
	defer tokens.Unlock()
	return tokens.m[origin]
}

// openNoGit opens the repository dir is in, looking upwards for it as git
// does.
func openNoGit(dir string) (*gogit.Repository, string, error) {
	r, err := gogit.PlainOpenWithOptions(dir, &gogit.PlainOpenOptions{DetectDotGit: true})
	if err != nil {
		return nil, "", fmt.Errorf("%s is not inside a Git working tree", dir)
	}
	wt, err := r.Worktree()
	if err != nil {
		return nil, "", err
	}
	return r, filepath.Clean(wt.Filesystem.Root()), nil
}

// rootNoGit is Root without git.
func rootNoGit(dir string) (string, error) {
	_, root, err := openNoGit(dir)
	return root, err
}

// originNoGit is OriginURL without git.
func originNoGit(dir string) (string, error) {
	r, _, err := openNoGit(dir)
	if err != nil {
		return "", err
	}
	rem, err := r.Remote("origin")
	if err != nil {
		return "", err
	}
	if urls := rem.Config().URLs; len(urls) > 0 {
		return urls[0], nil
	}
	return "", errors.New("the remote origin has no URL")
}
