package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsic404/kos-sdk/packaging"
)

func writePackAsset(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create asset directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write asset %q: %v", name, err)
	}
}

func packEntries(t *testing.T, archive []byte) map[string][]byte {
	t.Helper()
	compressed, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatalf("open package archive: %v", err)
	}
	defer compressed.Close()
	reader := tar.NewReader(compressed)
	entries := map[string][]byte{}
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("read package archive: %v", err)
		}
		content, err := io.ReadAll(reader)
		if err != nil {
			t.Fatalf("read archive entry %q: %v", header.Name, err)
		}
		entries[header.Name] = content
	}
	return entries
}

func TestRun__writesArchiveAndDefaultDigestBesideOutput(t *testing.T) {
	root := t.TempDir()
	assets := filepath.Join(root, "assets")
	writePackAsset(t, assets, "settings/index.html", "<html>settings</html>")
	writePackAsset(t, assets, "settings/app.js", "console.log('settings')")
	out := filepath.Join(root, "dist", "kos-settings.tar")

	if err := run(assets, out, ""); err != nil {
		t.Fatalf("run: %v", err)
	}
	archive, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read package archive: %v", err)
	}
	digestText, err := os.ReadFile(out + ".digest")
	if err != nil {
		t.Fatalf("read default digest file: %v", err)
	}
	if !bytes.HasSuffix(digestText, []byte("\n")) || bytes.Count(digestText, []byte("\n")) != 1 {
		t.Fatalf("digest file = %q, want one line with a trailing newline", digestText)
	}
	digest := strings.TrimSuffix(string(digestText), "\n")
	if !strings.HasPrefix(digest, "sha256:") {
		t.Fatalf("digest = %q, want its sha256 wire form", digest)
	}
	verified, err := packaging.Verify(archive, packaging.Digest(digest))
	if err != nil {
		t.Fatalf("verify the written package: %v", err)
	}
	entries := packEntries(t, archive)
	if _, present := entries[packaging.ManifestEntry]; !present {
		t.Fatalf("archive entries %v lack the manifest", entries)
	}
	for _, path := range []string{"assets/settings/index.html", "assets/settings/app.js"} {
		if _, present := entries[path]; !present {
			t.Fatalf("archive entries %v lack %q", entries, path)
		}
	}
	if len(verified.Assets) != 2 {
		t.Fatalf("verified assets = %+v, want both UI files", verified.Assets)
	}
}

func TestRun__writesExplicitDigestPathAndCreatesParents(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "nested", "deeper", "kos-settings.tar")
	digestOut := filepath.Join(root, "nested", "deeper", "digest.txt")

	// A distribution with no UI assets still packs: the directory being absent
	// is an empty asset set.
	if err := run(filepath.Join(root, "missing-assets"), out, digestOut); err != nil {
		t.Fatalf("run: %v", err)
	}
	archive, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read package archive: %v", err)
	}
	digestText, err := os.ReadFile(digestOut)
	if err != nil {
		t.Fatalf("read explicit digest file: %v", err)
	}
	digest := strings.TrimSuffix(string(digestText), "\n")
	if digest == string(digestText) {
		t.Fatalf("digest file = %q, want a trailing newline", digestText)
	}
	verified, err := packaging.Verify(archive, packaging.Digest(digest))
	if err != nil {
		t.Fatalf("verify the written package: %v", err)
	}
	if len(verified.Assets) != 0 {
		t.Fatalf("verified assets = %+v, want none", verified.Assets)
	}
}

func TestRun__fileAssetsPathIsReported(t *testing.T) {
	root := t.TempDir()
	assets := filepath.Join(root, "assets")
	if err := os.WriteFile(assets, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("write assets file: %v", err)
	}
	out := filepath.Join(root, "dist", "kos-settings.tar")
	if err := run(assets, out, ""); err == nil {
		t.Fatal("run accepted a file as the assets directory")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("failed run wrote the package %q: %v", out, err)
	}
}

func TestRun__outputUnderAFileIsReported(t *testing.T) {
	root := t.TempDir()
	blocker := filepath.Join(root, "blocker")
	if err := os.WriteFile(blocker, []byte("file"), 0o644); err != nil {
		t.Fatalf("write blocking file: %v", err)
	}
	out := filepath.Join(blocker, "kos-settings.tar")
	if err := run(filepath.Join(root, "missing-assets"), out, ""); err == nil {
		t.Fatal("run created a package under a regular file")
	}
}

func TestRun__packageWriteFailureIsReported(t *testing.T) {
	root := t.TempDir()
	out := t.TempDir()
	err := run(filepath.Join(root, "missing-assets"), out, filepath.Join(root, "digest.txt"))
	if err == nil {
		t.Fatal("run wrote a package over an existing directory")
	}
	if !strings.Contains(err.Error(), "write package") {
		t.Fatalf("error = %q, want it to name the package write", err)
	}
}

func TestRun__digestWriteFailureIsReported(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "dist", "kos-settings.tar")
	digestOut := t.TempDir()
	err := run(filepath.Join(root, "missing-assets"), out, digestOut)
	if err == nil {
		t.Fatal("run wrote the digest over an existing directory")
	}
	if !strings.Contains(err.Error(), "write digest") {
		t.Fatalf("error = %q, want it to name the digest write", err)
	}
}
