// Command synccorpus verifies, fetches, or restores the pinned upstream syntax
// corpus described by testdata/upstream/manifest.json.
//
// Without flags it verifies every pinned file offline against its SHA-256.
//
//	-sync    download pinned files that are missing or differ locally
//	-remote  verify remote content without writing files
//
// -sync and -remote are mutually exclusive. The manifest is the provenance
// source of truth: revisions never advance here.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	userAgent   = "twig-upstream-sync"
	requestWait = 60 * time.Second
)

var (
	revisionPattern  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	sha256Pattern    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	repositoryPath   = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	unsafePathChunks = "../"
)

type source struct {
	Repository string `json:"repository"`
	Revision   string `json:"revision"`
	License    string `json:"license"`
	LicenseURL string `json:"license_url"`
}

type pinnedFile struct {
	Path     string `json:"path"`
	Source   string `json:"source"`
	Upstream string `json:"upstream"`
	SHA256   string `json:"sha256"`
}

type manifest struct {
	Version int               `json:"version"`
	Sources map[string]source `json:"sources"`
	Files   []pinnedFile      `json:"files"`
}

func main() {
	sync := flag.Bool("sync", false, "download pinned files that differ locally")
	remote := flag.Bool("remote", false, "verify remote content without writing files")
	flag.Parse()
	if *sync && *remote {
		fmt.Fprintln(os.Stderr, "upstream sync failed: -sync and -remote are mutually exclusive")
		os.Exit(2)
	}
	if err := run(*sync, *remote); err != nil {
		fmt.Fprintf(os.Stderr, "upstream sync failed: %v\n", err)
		os.Exit(1)
	}
}

func run(sync, remote bool) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	corpus := filepath.Join(root, filepath.FromSlash("testdata/upstream"))
	man, err := loadManifest(filepath.Join(corpus, "manifest.json"))
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: requestWait}
	checked, fetched, restored := 0, 0, 0
	for _, item := range man.Files {
		local := filepath.Join(corpus, filepath.FromSlash(item.Path))
		src := man.Sources[item.Source]

		data, err := os.ReadFile(local)
		switch {
		case err == nil && bytes.Equal(sum(data), mustHex(item.SHA256)):
			if !remote {
				checked++
				continue
			}
		case err == nil && !sync:
			return fmt.Errorf("content differs from manifest: %s", item.Path)
		case !os.IsNotExist(err) && err != nil:
			return err
		case err != nil && !sync && !remote:
			return fmt.Errorf("missing pinned file: %s", item.Path)
		}

		remoteBytes, err := fetch(client, src, item.Upstream)
		if err != nil {
			return err
		}
		if !bytes.Equal(sum(remoteBytes), mustHex(item.SHA256)) {
			return fmt.Errorf("remote content differs from pinned SHA-256: %s", item.Path)
		}
		fetched++
		if sync {
			if err := writeAtomic(local, remoteBytes); err != nil {
				return err
			}
			restored++
		}
		checked++
	}
	fmt.Printf("verified %d files from %d pinned sources; remote fetched %d; restored %d\n",
		checked, len(man.Sources), fetched, restored)
	return nil
}

// repoRoot walks up from the working directory to the go.mod that owns this
// module, so the tool runs from anywhere inside the repository.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !info.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod found above the working directory")
		}
		dir = parent
	}
}

func loadManifest(path string) (manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return manifest{}, err
	}
	var man manifest
	if err := json.Unmarshal(data, &man); err != nil {
		return manifest{}, fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	if man.Version != 1 {
		return manifest{}, errors.New("manifest version must be 1")
	}
	if len(man.Sources) == 0 || len(man.Files) == 0 {
		return manifest{}, errors.New("manifest must contain sources and files")
	}
	seen := make(map[string]bool, len(man.Files))
	for _, item := range man.Files {
		if item.Path == "" || item.Source == "" || item.Upstream == "" || item.SHA256 == "" {
			return manifest{}, fmt.Errorf("file entry missing a key: %+v", item)
		}
		for _, path := range []string{item.Path, item.Upstream} {
			if path != filepath.ToSlash(filepath.Clean(filepath.FromSlash(path))) ||
				strings.Contains(path, unsafePathChunks) {
				return manifest{}, fmt.Errorf("unsafe path in %q", item.Path)
			}
		}
		if seen[item.Path] {
			return manifest{}, fmt.Errorf("duplicate local path: %s", item.Path)
		}
		seen[item.Path] = true
		src, ok := man.Sources[item.Source]
		if !ok || !revisionPattern.MatchString(src.Revision) {
			return manifest{}, fmt.Errorf("invalid or missing source revision: %s", item.Source)
		}
		if !sha256Pattern.MatchString(item.SHA256) {
			return manifest{}, fmt.Errorf("invalid SHA-256: %s", item.Path)
		}
		if src.License == "" || src.LicenseURL == "" {
			return manifest{}, fmt.Errorf("missing license attribution: %s", item.Source)
		}
	}
	return man, nil
}

func fetch(client *http.Client, src source, upstream string) ([]byte, error) {
	if !repositoryPath.MatchString(src.Repository) {
		return nil, fmt.Errorf("invalid repository: %s", src.Repository)
	}
	parts := strings.Split(upstream, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	address := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s",
		src.Repository, src.Revision, strings.Join(parts, "/"))

	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", address, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 128<<20))
}

// writeAtomic installs data at path via a sibling temporary file, so a failed
// download can never leave a half-written fixture behind.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".synccorpus-")
	if err != nil {
		return err
	}
	name := temp.Name()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	return os.Rename(name, path)
}

func sum(data []byte) []byte {
	digest := sha256.Sum256(data)
	return digest[:]
}

func mustHex(want string) []byte {
	raw, err := hex.DecodeString(want)
	if err != nil {
		panic("synccorpus: invalid manifest SHA-256: " + want)
	}
	return raw
}
