package lib

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	git "github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/config"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/go-git/go-git/v6/storage/memory"
	fssync "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
)

// FetchedTree holds the peeled commit id and recursive filesystem_sync entries at subpath.
type FetchedTree struct {
	CommitID string
	Entries  []fssync.Entry
}

// FetchEntries fetches identifier from url into an in-memory repository using pure-Go go-git/v6
// (no git binary) and reads the tree at subpath. A full commit hex is fetched directly;
// refs/heads/* and refs/tags/* fetch that exact ref; bare names fetch both with branches winning.
// Annotated tags are peeled to their target commit.
func FetchEntries(ctx context.Context, url, identifier, subpath string) (FetchedTree, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return FetchedTree{}, errors.New("git url is required")
	}
	id, err := NormalizeIdentifier(identifier)
	if err != nil {
		return FetchedTree{}, err
	}
	sub, err := NormalizeSubpath(subpath)
	if err != nil {
		return FetchedTree{}, err
	}

	repo, err := git.Init(memory.NewStorage())
	if err != nil {
		return FetchedTree{}, fmt.Errorf("init memory git repo: %w", err)
	}
	remote, err := repo.CreateRemote(&config.RemoteConfig{
		Name: "origin",
		URLs: []string{url},
	})
	if err != nil {
		return FetchedTree{}, fmt.Errorf("configure remote: %w", err)
	}

	commitID, err := fetchAndResolveCommit(ctx, remote, repo, id)
	if err != nil {
		return FetchedTree{}, err
	}
	entries, err := ReadCommitEntries(repo, commitID, sub)
	if err != nil {
		return FetchedTree{}, err
	}
	return FetchedTree{
		CommitID: commitID.String(),
		Entries:  entries,
	}, nil
}

func fetchOneSpec(ctx context.Context, remote *git.Remote, spec config.RefSpec, depth int) error {
	opts := &git.FetchOptions{
		RemoteName: "origin",
		RefSpecs:   []config.RefSpec{spec},
		Depth:      depth,
		Tags:       git.NoTags,
		Force:      true,
	}
	err := remote.FetchContext(ctx, opts)
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) && depth > 0 {
		full := *opts
		full.Depth = 0
		err = remote.FetchContext(ctx, &full)
	}
	if errors.Is(err, git.NoErrAlreadyUpToDate) {
		return nil
	}
	return err
}

func fetchAndResolveCommit(ctx context.Context, remote *git.Remote, repo *git.Repository, id string) (plumbing.Hash, error) {
	if isCommitHex(id) {
		spec := config.RefSpec("+" + id + ":refs/lariv/sync")
		err := fetchOneSpec(ctx, remote, spec, 0)
		if err != nil {
			// Fall back to fetching all branches/tags for remotes that disallow unadvertised object fetches.
			err2 := remote.FetchContext(ctx, &git.FetchOptions{
				RemoteName: "origin",
				RefSpecs: []config.RefSpec{
					config.RefSpec("+refs/heads/*:refs/remotes/origin/*"),
					config.RefSpec("+refs/tags/*:refs/tags/*"),
				},
				Tags:  git.AllTags,
				Force: true,
			})
			if err2 != nil && !errors.Is(err2, git.NoErrAlreadyUpToDate) {
				return plumbing.ZeroHash, fmt.Errorf("fetch commit %q: %w", id, err)
			}
		}
		return peelHashToCommit(repo, plumbing.NewHash(id))
	}
	if name, ok := strings.CutPrefix(id, "refs/heads/"); ok {
		if err := fetchOneSpec(ctx, remote, config.RefSpec("+refs/heads/"+name+":refs/lariv/sync"), 1); err != nil {
			return plumbing.ZeroHash, fmt.Errorf("fetch branch %q: %w", id, err)
		}
		return resolveFetchedCommit(repo, id)
	}
	if name, ok := strings.CutPrefix(id, "refs/tags/"); ok {
		if err := fetchOneSpec(ctx, remote, config.RefSpec("+refs/tags/"+name+":refs/lariv/sync"), 1); err != nil {
			return plumbing.ZeroHash, fmt.Errorf("fetch tag %q: %w", id, err)
		}
		return resolveFetchedCommit(repo, id)
	}
	// Bare identifier: try branch first (branch wins when both exist), then tag.
	if err := fetchOneSpec(ctx, remote, config.RefSpec("+refs/heads/"+id+":refs/lariv/sync-head"), 1); err == nil {
		if h, ok, peelErr := peelCommit(repo, "refs/lariv/sync-head"); peelErr != nil {
			return plumbing.ZeroHash, peelErr
		} else if ok {
			return h, nil
		}
	}
	if err := fetchOneSpec(ctx, remote, config.RefSpec("+refs/tags/"+id+":refs/lariv/sync-tag"), 1); err == nil {
		if h, ok, peelErr := peelCommit(repo, "refs/lariv/sync-tag"); peelErr != nil {
			return plumbing.ZeroHash, peelErr
		} else if ok {
			return h, nil
		}
	}
	return plumbing.ZeroHash, fmt.Errorf("git identifier %q was not found", id)
}

func peelCommit(repo *git.Repository, refName plumbing.ReferenceName) (plumbing.Hash, bool, error) {
	ref, err := repo.Reference(refName, true)
	if err != nil {
		if errors.Is(err, plumbing.ErrReferenceNotFound) {
			return plumbing.ZeroHash, false, nil
		}
		return plumbing.ZeroHash, false, err
	}
	hash, err := peelHashToCommit(repo, ref.Hash())
	if err != nil {
		return plumbing.ZeroHash, false, err
	}
	return hash, true, nil
}

func peelHashToCommit(repo *git.Repository, h plumbing.Hash) (plumbing.Hash, error) {
	cur := h
	for i := 0; i < 8; i++ {
		if _, err := repo.CommitObject(cur); err == nil {
			return cur, nil
		}
		tag, err := repo.TagObject(cur)
		if err != nil {
			return plumbing.ZeroHash, fmt.Errorf("object %s is not a commit or tag: %w", h, err)
		}
		cur = tag.Target
	}
	return plumbing.ZeroHash, fmt.Errorf("tag %s nested too deeply", h)
}

func resolveFetchedCommit(repo *git.Repository, identifier string) (plumbing.Hash, error) {
	if isCommitHex(identifier) {
		h := plumbing.NewHash(identifier)
		return peelHashToCommit(repo, h)
	}
	if strings.HasPrefix(identifier, "refs/heads/") || strings.HasPrefix(identifier, "refs/tags/") {
		h, ok, err := peelCommit(repo, "refs/lariv/sync")
		if err != nil {
			return plumbing.ZeroHash, err
		}
		if !ok {
			return plumbing.ZeroHash, fmt.Errorf("git identifier %q was not found", identifier)
		}
		return h, nil
	}
	if h, ok, err := peelCommit(repo, "refs/lariv/sync-head"); err != nil {
		return plumbing.ZeroHash, err
	} else if ok {
		return h, nil
	}
	if h, ok, err := peelCommit(repo, "refs/lariv/sync-tag"); err != nil {
		return plumbing.ZeroHash, err
	} else if ok {
		return h, nil
	}
	return plumbing.ZeroHash, fmt.Errorf("git identifier %q was not found", identifier)
}

// ReadCommitEntries reads all files and directories under subpath from commitID in repo.
func ReadCommitEntries(repo *git.Repository, commitID plumbing.Hash, subpath string) ([]fssync.Entry, error) {
	sub, err := NormalizeSubpath(subpath)
	if err != nil {
		return nil, err
	}
	commit, err := repo.CommitObject(commitID)
	if err != nil {
		return nil, fmt.Errorf("read commit %s: %w", commitID, err)
	}
	root, err := commit.Tree()
	if err != nil {
		return nil, fmt.Errorf("read root tree: %w", err)
	}
	target := root
	if sub != "" {
		entry, err := root.FindEntry(sub)
		if err != nil {
			return nil, fmt.Errorf("subpath %q was not found", sub)
		}
		if entry.Mode != filemode.Dir {
			return nil, fmt.Errorf("subpath %q is not a directory", sub)
		}
		target, err = repo.TreeObject(entry.Hash)
		if err != nil {
			return nil, fmt.Errorf("open subtree %q: %w", sub, err)
		}
	}
	return readTree(repo, target)
}

func readTree(repo *git.Repository, tree *object.Tree) ([]fssync.Entry, error) {
	entries := make([]fssync.Entry, 0, len(tree.Entries))
	for _, te := range tree.Entries {
		switch te.Mode {
		case filemode.Submodule:
			return nil, fmt.Errorf("submodule %q is not supported", te.Name)
		case filemode.Dir:
			child, err := repo.TreeObject(te.Hash)
			if err != nil {
				return nil, fmt.Errorf("open tree %q: %w", te.Name, err)
			}
			children, err := readTree(repo, child)
			if err != nil {
				return nil, err
			}
			entries = append(entries, fssync.Entry{
				Name:     te.Name,
				Kind:     fssync.KindDirectory,
				Children: children,
			})
		default:
			blob, err := repo.BlobObject(te.Hash)
			if err != nil {
				return nil, fmt.Errorf("open blob %q: %w", te.Name, err)
			}
			rc, err := blob.Reader()
			if err != nil {
				return nil, fmt.Errorf("read blob %q: %w", te.Name, err)
			}
			data, readErr := io.ReadAll(rc)
			_ = rc.Close()
			if readErr != nil {
				return nil, fmt.Errorf("read blob bytes %q: %w", te.Name, readErr)
			}
			entries = append(entries, fssync.Entry{
				Name:    te.Name,
				Kind:    fssync.KindFile,
				Content: data,
			})
		}
	}
	return entries, nil
}
