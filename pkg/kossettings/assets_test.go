package kossettings

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tsic404/kos-sdk/packaging"
)

func writeAssetFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create asset directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write asset %q: %v", name, err)
	}
}

func TestAssets__readsNestedFilesSortedWithPackagePaths(t *testing.T) {
	root := t.TempDir()
	writeAssetFile(t, root, "settings/index.html", "<html>settings</html>")
	writeAssetFile(t, root, "settings/app.js", "console.log('settings')")
	writeAssetFile(t, root, "icon.svg", "<svg/>")

	assets, err := Assets(root)
	if err != nil {
		t.Fatalf("read assets: %v", err)
	}
	want := []struct {
		path    string
		content string
	}{
		{packaging.AssetPrefix + "icon.svg", "<svg/>"},
		{packaging.AssetPrefix + "settings/app.js", "console.log('settings')"},
		{packaging.AssetPrefix + "settings/index.html", "<html>settings</html>"},
	}
	if len(assets) != len(want) {
		t.Fatalf("assets = %+v, want %d files", assets, len(want))
	}
	for index, expected := range want {
		if assets[index].Path != expected.path {
			t.Fatalf("asset %d path = %q, want %q", index, assets[index].Path, expected.path)
		}
		if !bytes.Equal(assets[index].Content, []byte(expected.content)) {
			t.Fatalf("asset %q content = %q, want %q", assets[index].Path, assets[index].Content, expected.content)
		}
	}
}

func TestAssets__emptyDirectoryYieldsNoAssets(t *testing.T) {
	assets, err := Assets(t.TempDir())
	if err != nil {
		t.Fatalf("read assets: %v", err)
	}
	if len(assets) != 0 {
		t.Fatalf("assets = %+v, want none", assets)
	}
}

func TestAssets__missingDirectoryYieldsNoAssets(t *testing.T) {
	assets, err := Assets(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("read missing assets directory: %v", err)
	}
	if assets != nil {
		t.Fatalf("assets = %+v, want nil for a distribution without UI files", assets)
	}
}

func TestAssets__filePathIsNotAValidAssetDirectory(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "settings.js")
	if err := os.WriteFile(path, []byte("asset"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	assets, err := Assets(path)
	if err == nil {
		t.Fatalf("reading the file %q as a directory returned %+v", path, assets)
	}
	if !bytes.Contains([]byte(err.Error()), []byte("not a directory")) {
		t.Fatalf("error = %q, want it to explain the path is not a directory", err)
	}
}
