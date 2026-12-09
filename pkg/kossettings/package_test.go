package kossettings

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tsic404/kos-sdk/packaging"
	"github.com/tsic404/kosd/pkg/extension"
)

func archiveEntries(t *testing.T, archive []byte) ([]string, map[string][]byte) {
	t.Helper()
	compressed, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatalf("open package archive: %v", err)
	}
	defer compressed.Close()
	reader := tar.NewReader(compressed)
	order := []string{}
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
		if _, duplicated := entries[header.Name]; duplicated {
			t.Fatalf("archive carries %q twice", header.Name)
		}
		order = append(order, header.Name)
		entries[header.Name] = content
	}
	return order, entries
}

func TestBuild__archiveVerifiesAndIsDeterministic(t *testing.T) {
	first, firstArchive, err := Build(nil)
	if err != nil {
		t.Fatalf("build the bare package: %v", err)
	}
	second, secondArchive, err := Build(nil)
	if err != nil {
		t.Fatalf("build the bare package again: %v", err)
	}
	if first.Digest != second.Digest {
		t.Fatalf("digests = %s and %s, want the same content to keep the same digest", first.Digest, second.Digest)
	}
	if !bytes.Equal(firstArchive, secondArchive) {
		t.Fatal("the same declaration produced different archive bytes")
	}
	verified, err := packaging.Verify(firstArchive, first.Digest)
	if err != nil {
		t.Fatalf("verify the built package: %v", err)
	}
	if len(verified.Assets) != 0 {
		t.Fatalf("bare package carries assets %+v", verified.Assets)
	}
	if verified.Manifest.Identifier != Identifier || verified.Manifest.Version != Version {
		t.Fatalf("packaged identity = %q/%q, want %q/%q", verified.Manifest.Identifier, verified.Manifest.Version, Identifier, Version)
	}
}

func TestBuild__digestCoversTheManifestAndEveryAsset(t *testing.T) {
	bare, _, err := Build(nil)
	if err != nil {
		t.Fatalf("build the bare package: %v", err)
	}
	manifest, err := Manifest()
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	packed, _, err := packaging.Pack(manifest, nil)
	if err != nil {
		t.Fatalf("pack the manifest alone: %v", err)
	}
	if packed.Digest != bare.Digest {
		t.Fatalf("packed digest = %s, built digest = %s, want the build to cover the manifest", packed.Digest, bare.Digest)
	}

	changedManifest := map[string]any{}
	for field, value := range manifest {
		changedManifest[field] = value
	}
	changedManifest["version"] = "9.9.9"
	changed, _, err := packaging.Pack(changedManifest, nil)
	if err != nil {
		t.Fatalf("pack the changed manifest: %v", err)
	}
	if changed.Digest == bare.Digest {
		t.Fatal("changing the declaration did not change the package digest")
	}

	first, _, err := Build([]packaging.Asset{{Path: packaging.AssetPrefix + "settings.js", Content: []byte("v1")}})
	if err != nil {
		t.Fatalf("build with one asset: %v", err)
	}
	second, _, err := Build([]packaging.Asset{{Path: packaging.AssetPrefix + "settings.js", Content: []byte("v2")}})
	if err != nil {
		t.Fatalf("build with a changed asset: %v", err)
	}
	if first.Digest == bare.Digest {
		t.Fatal("adding an asset did not change the package digest")
	}
	if first.Digest == second.Digest {
		t.Fatal("changing an asset did not change the package digest")
	}
}

func TestBuild__changedAssetFailsVerificationAgainstOldDigest(t *testing.T) {
	original, archive, err := Build([]packaging.Asset{{Path: packaging.AssetPrefix + "settings.js", Content: []byte("v1")}})
	if err != nil {
		t.Fatalf("build the original package: %v", err)
	}
	if _, err := packaging.Verify(archive, original.Digest); err != nil {
		t.Fatalf("the original package does not verify against its own digest: %v", err)
	}
	updated, _, err := Build([]packaging.Asset{{Path: packaging.AssetPrefix + "settings.js", Content: []byte("v2")}})
	if err != nil {
		t.Fatalf("build the package with the changed asset: %v", err)
	}
	_, err = packaging.Verify(archive, updated.Digest)
	if err == nil {
		t.Fatal("the old archive verified against the digest of the changed content")
	}
	if !errors.Is(err, packaging.ErrDigestMismatch) {
		t.Fatalf("verification error = %v, want a digest mismatch", err)
	}
}

func TestBuild__archiveManifestParsesInKernelAndMatchesDeclaration(t *testing.T) {
	_, archive, err := Build(nil)
	if err != nil {
		t.Fatalf("build the bare package: %v", err)
	}
	order, entries := archiveEntries(t, archive)
	if len(order) != 2 || order[0] != packaging.ManifestEntry || order[1] != packaging.DigestEntry {
		t.Fatalf("archive entries = %v, want %q and %q", order, packaging.ManifestEntry, packaging.DigestEntry)
	}
	manifestJSON, present := entries[packaging.ManifestEntry]
	if !present {
		t.Fatalf("archive carries no %q entry", packaging.ManifestEntry)
	}
	parsed, err := extension.Parse(manifestJSON)
	if err != nil {
		t.Fatalf("the kernel rejects the packaged manifest: %v", err)
	}
	if parsed.Identifier != Identifier {
		t.Fatalf("packaged identifier = %q, want %q", parsed.Identifier, Identifier)
	}
	want := Declaration()
	for _, class := range []string{"pages", "settings"} {
		var got, expected any
		if class == "pages" {
			got, expected = parsed.Contributions.Pages, want.Contributions.Pages
		} else {
			got, expected = parsed.Contributions.Settings, want.Contributions.Settings
		}
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(expected)
		if !bytes.Equal(gotJSON, wantJSON) {
			t.Fatalf("packaged %q = %s, want %s", class, gotJSON, wantJSON)
		}
	}
}

func TestBuild__archiveCarriesAssetsAtPrefixWithExactBytes(t *testing.T) {
	root := t.TempDir()
	writeAssetFile(t, root, "settings/index.html", "<html>settings</html>")
	writeAssetFile(t, root, "settings/app.js", "console.log('settings')")
	assets, err := Assets(root)
	if err != nil {
		t.Fatalf("read assets: %v", err)
	}
	pkg, archive, err := Build(assets)
	if err != nil {
		t.Fatalf("build the package with assets: %v", err)
	}
	verified, err := packaging.Verify(archive, pkg.Digest)
	if err != nil {
		t.Fatalf("verify the package with assets: %v", err)
	}
	if len(verified.Assets) != len(assets) {
		t.Fatalf("verified assets = %+v, want %d", verified.Assets, len(assets))
	}
	_, entries := archiveEntries(t, archive)
	for index, asset := range assets {
		packaged := verified.Assets[index]
		if packaged.Path != asset.Path || !bytes.Equal(packaged.Content, asset.Content) {
			t.Fatalf("verified asset %d = %q %q, want %q %q", index, packaged.Path, packaged.Content, asset.Path, asset.Content)
		}
		if content, present := entries[asset.Path]; !present || !bytes.Equal(content, asset.Content) {
			t.Fatalf("archive entry %q = %q/%v, want the asset bytes", asset.Path, content, present)
		}
	}
	if _, present := entries[packaging.ManifestEntry]; !present {
		t.Fatalf("archive entries %v lack the manifest", entries)
	}
	if _, present := entries[packaging.DigestEntry]; !present {
		t.Fatalf("archive entries %v lack the digest", entries)
	}
}

func TestBuild__rejectsAssetsOutsideTheAssetNamespace(t *testing.T) {
	pkg, archive, err := Build([]packaging.Asset{{Path: "settings.js", Content: []byte("v1")}})
	if err == nil {
		t.Fatalf("invalid asset path built %+v with %d archive bytes", pkg, len(archive))
	}
	if !bytes.Contains([]byte(err.Error()), []byte("kos-settings")) {
		t.Fatalf("error = %q, want it to name the packed product", err)
	}
	if pkg.Digest != "" {
		t.Fatalf("failed build returned the digest %q", pkg.Digest)
	}
}

// TestBuild__firstPartyAndThirdPartyArchivesShareEntryStructure checks SDK-C-4
// across two artifacts: a third-party declaration written independently of this
// product's manifest is packed through the SDK, and its real archive carries the
// same entries in the same order as this product's archive.
func TestBuild__firstPartyAndThirdPartyArchivesShareEntryStructure(t *testing.T) {
	_, firstParty, err := Build(nil)
	if err != nil {
		t.Fatalf("build the product package: %v", err)
	}
	thirdPartyManifest := map[string]any{
		"identifier": "third-party-demo", "version": "1.0.0", "frameworkVersion": ">=1.0 <2.0",
		"contributions": map[string]any{"pages": []any{map[string]any{"id": "demo"}}},
		"dependencies":  map[string]any{},
		"permissions":   []any{},
		"configuration": map[string]any{},
		"retention":     []any{},
	}
	_, thirdParty, err := packaging.Pack(thirdPartyManifest, nil)
	if err != nil {
		t.Fatalf("pack the third-party declaration: %v", err)
	}
	firstOrder, firstEntries := archiveEntries(t, firstParty)
	thirdOrder, thirdEntries := archiveEntries(t, thirdParty)
	if !slices.Equal(firstOrder, thirdOrder) {
		t.Fatalf("first-party entries = %v, third-party entries = %v", firstOrder, thirdOrder)
	}
	firstManifest, err := extension.Parse(firstEntries[packaging.ManifestEntry])
	if err != nil {
		t.Fatalf("parse the first-party manifest: %v", err)
	}
	thirdManifest, err := extension.Parse(thirdEntries[packaging.ManifestEntry])
	if err != nil {
		t.Fatalf("parse the third-party manifest: %v", err)
	}
	if firstManifest.Identifier == thirdManifest.Identifier {
		t.Fatalf("both archives carry identifier %q, want two independent declarations", firstManifest.Identifier)
	}
}

// TestBuild__realProductAssetsLandInArchiveWithDiskPathsAndBytes checks the
// shipped browser entry, not a temporary fixture: it reads the repository's
// assets directory, independently enumerates every file with its relative path
// and bytes, and requires the built archive to carry each one at
// assets/<relative path>. Removing the real settings entry therefore fails this
// case instead of passing on a synthetic asset (SETTINGS-TC-62, KSD-C-17).
func TestBuild__realProductAssetsLandInArchiveWithDiskPathsAndBytes(t *testing.T) {
	root := filepath.Join("..", "..", "assets")
	indexPath := filepath.Join(root, "settings", "index.html")
	indexBytes, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("read the real settings entry %q: %v", indexPath, err)
	}
	if len(indexBytes) == 0 {
		t.Fatalf("the real settings entry %q is empty", indexPath)
	}

	onDisk := map[string][]byte{}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		onDisk[packaging.AssetPrefix+filepath.ToSlash(relative)] = content
		return nil
	})
	if err != nil {
		t.Fatalf("enumerate the real assets under %q: %v", root, err)
	}
	entryPath := packaging.AssetPrefix + "settings/index.html"
	if _, present := onDisk[entryPath]; !present {
		t.Fatalf("the repository carries no %q; paths = %v", entryPath, slices.Sorted(maps.Keys(onDisk)))
	}
	if !bytes.Equal(onDisk[entryPath], indexBytes) {
		t.Fatalf("enumerated %q differs from the file read directly", entryPath)
	}

	assets, err := Assets(root)
	if err != nil {
		t.Fatalf("read the real assets: %v", err)
	}
	if len(assets) != len(onDisk) {
		t.Fatalf("Assets read %d files, want the %d on disk", len(assets), len(onDisk))
	}
	pkg, archive, err := Build(assets)
	if err != nil {
		t.Fatalf("build the real package: %v", err)
	}
	if _, err := packaging.Verify(archive, pkg.Digest); err != nil {
		t.Fatalf("the real package does not verify: %v", err)
	}
	_, entries := archiveEntries(t, archive)
	for path, content := range onDisk {
		packaged, present := entries[path]
		if !present {
			t.Fatalf("archive lacks %q; entries = %v", path, slices.Sorted(maps.Keys(entries)))
		}
		if !bytes.Equal(packaged, content) {
			t.Fatalf("archive entry %q differs from the file on disk", path)
		}
	}
	if !bytes.Equal(entries[entryPath], indexBytes) {
		t.Fatalf("archive entry %q does not carry the real settings entry bytes", entryPath)
	}
}
