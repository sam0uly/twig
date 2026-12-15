package git

import (
	"context"
	"fmt"
)

// RepoRoot is the work tree root of the repository twig was started in.
func RepoRoot() (string, error) {
	return RepoRootContext(context.Background())
}

func RepoRootContext(ctx context.Context) (string, error) {
	rc, err := openContext(ctx)
	if err != nil {
		return "", err
	}
	return rc.root, nil
}

// Cwd is the directory twig is working in, with symlinks resolved the way git
// resolves them. A path typed from here can be made relative to RepoRoot.
func Cwd() (string, error) {
	return CwdContext(context.Background())
}

func CwdContext(ctx context.Context) (string, error) {
	rc, err := openContext(ctx)
	if err != nil {
		return "", err
	}
	return rc.cwd, nil
}

// GitDir is the repository's own directory.
func GitDir() (string, error) {
	return GitDirContext(context.Background())
}

func GitDirContext(ctx context.Context) (string, error) {
	rc, err := openContext(ctx)
	if err != nil {
		return "", err
	}
	if rc.gitDir == "" {
		return "", fmt.Errorf("%w: no git directory", ErrNotARepository)
	}
	return rc.gitDir, nil
}
