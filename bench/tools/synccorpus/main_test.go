package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPinnedUpstreamFilesMatchManifest(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "upstream")
	man, err := loadManifest(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range man.Files {
		p := filepath.Join(dir, filepath.FromSlash(item.Path))
		data, err := os.ReadFile(p)
		if err != nil {
			t.Errorf("%s: %v", item.Path, err)
			continue
		}
		if !bytes.Equal(sum(data), mustHex(item.SHA256)) {
			t.Errorf("%s: content does not match pinned SHA-256", item.Path)
		}
	}
}
