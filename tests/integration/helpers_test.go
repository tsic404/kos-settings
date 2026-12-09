// Package integration keeps the assertions the settings unit tests cannot
// judge alone: the extension artifact installs and withdraws only its own
// contributions, the page projection trims actions and entries by session
// role, and the settings domain's writes are read back through the page.
//
// The cases run over the same in-memory kernel seams the product's own tests
// use; they are contract evidence, not the live control-plane process. They
// are deliberately not counted in the unit-test coverage.
package integration

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/tsic404/kos-sdk/packaging"
	"github.com/tsic404/kosd/pkg/extension"

	"github.com/tsic404/kos-settings/pkg/kossettings"
)

const (
	componentName  = "settings"
	windowValue    = "Sun 02:00-04:00"
	otherWindow    = "Mon 02:00-04:00"
	applicationNS  = "default"
	ownedApp       = "mine"
	sharedApp      = "shared"
	privateApp     = "private"
	volumeDataName = "data"
)

// settingsPackage builds the product's real artifact with one UI asset and
// derives the install request from it: the archive is verified against the
// SDK digest, and the declaration bytes the kernel's install gate parses are
// read out of the archive's manifest entry instead of being written here.
func settingsPackage(t *testing.T, created time.Time) extension.Request {
	t.Helper()
	assets := []packaging.Asset{{
		Path:    packaging.AssetPrefix + "settings/index.html",
		Content: []byte("<!doctype html><title>系统设置</title>"),
	}}
	built, archive, err := kossettings.Build(assets)
	if err != nil {
		t.Fatalf("build the kos-settings package: %v", err)
	}
	if _, err := packaging.Verify(archive, built.Digest); err != nil {
		t.Fatalf("the built package does not verify against its own digest: %v", err)
	}
	declaration := packagedManifest(t, archive)
	return extension.Request{
		Name:    componentName,
		Created: created,
		Package: &extension.Package{
			Reference: componentName + "-package",
			Digest:    extension.DigestOf(declaration),
			Content:   declaration,
		},
	}
}

// packagedManifest returns the declaration document carried in the package's
// manifest entry.
func packagedManifest(t *testing.T, archive []byte) []byte {
	t.Helper()
	reader, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatalf("open the package archive: %v", err)
	}
	defer reader.Close()
	tarReader := tar.NewReader(reader)
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read the package archive: %v", err)
		}
		if header.Name != packaging.ManifestEntry {
			continue
		}
		content, err := io.ReadAll(tarReader)
		if err != nil {
			t.Fatalf("read the packaged manifest: %v", err)
		}
		return content
	}
	t.Fatalf("the package carries no %q entry", packaging.ManifestEntry)
	return nil
}

// install evaluates the given live requests with the kernel's own install
// rules and returns the projection their contributions produce (KOSD-C-17,
// KOSD-C-28).
func install(t *testing.T, requests ...extension.Request) *extension.Registry {
	t.Helper()
	return extension.Evaluate(requests).Registry
}

// component returns one install outcome by name.
func component(t *testing.T, requests []extension.Request, name string) extension.ComponentResult {
	t.Helper()
	for _, result := range extension.Evaluate(requests).Components {
		if result.Name == name {
			return result
		}
	}
	t.Fatalf("evaluation has no component %q", name)
	return extension.ComponentResult{}
}

// pageIDs lists the page identities a projection serves.
func pageIDs(registry *extension.Registry) map[string]bool {
	ids := map[string]bool{}
	for _, page := range registry.Pages() {
		ids[page.ID] = true
	}
	return ids
}

// settingIDs lists the setting identities a projection serves.
func settingIDs(registry *extension.Registry) map[string]bool {
	ids := map[string]bool{}
	for _, setting := range registry.Settings() {
		ids[setting.ID] = true
	}
	return ids
}

// nodesResource is the node list the maintenance cases shape.
var nodesResource = schema.GroupVersionResource{Version: "v1", Resource: "nodes"}

// fixedCreated is the install timestamp the cases share.
func fixedCreated() time.Time { return time.Unix(1, 0) }

// userValueList decodes one item's value as the row list the user page renders.
func userValueList(t *testing.T, items map[string]map[string]any, id string) []map[string]any {
	t.Helper()
	raw, ok := items[id]["value"].([]any)
	if !ok {
		t.Fatalf("item %q value is not a list: %v", id, items[id]["value"])
	}
	rows := make([]map[string]any, 0, len(raw))
	for _, entry := range raw {
		row, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("item %q row is not an object: %v", id, entry)
		}
		rows = append(rows, row)
	}
	return rows
}

// rowNamed returns the row whose name field equals name.
func rowNamed(t *testing.T, rows []map[string]any, name string) map[string]any {
	t.Helper()
	if row := rowNamedOrNil(rows, name); row != nil {
		return row
	}
	t.Fatalf("rows %v carry no row named %q", rows, name)
	return nil
}

// rowNamedOrNil returns the row whose name field equals name, or nil.
func rowNamedOrNil(rows []map[string]any, name string) map[string]any {
	for _, row := range rows {
		if row["name"] == name {
			return row
		}
	}
	return nil
}
