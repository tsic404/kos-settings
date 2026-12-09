package kossettings

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/tsic404/kosd/pkg/extension"
)

func TestManifest__closedTopLevelFieldSet(t *testing.T) {
	manifest, err := Manifest()
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	fields := make([]string, 0, len(manifest))
	for field := range manifest {
		fields = append(fields, field)
	}
	slices.Sort(fields)
	want := []string{
		"configuration", "contributions", "dependencies", "frameworkVersion",
		"identifier", "permissions", "retention", "version",
	}
	if !slices.Equal(fields, want) {
		t.Fatalf("manifest fields = %v, want the closed set %v", fields, want)
	}

	contributions, ok := manifest["contributions"].(map[string]any)
	if !ok {
		t.Fatalf("contributions = %v, want an object", manifest["contributions"])
	}
	classes := make([]string, 0, len(contributions))
	for class := range contributions {
		classes = append(classes, class)
	}
	slices.Sort(classes)
	if !slices.Equal(classes, []string{"pages", "settings"}) {
		t.Fatalf("contribution classes = %v, want pages and settings", classes)
	}

	dependencies, ok := manifest["dependencies"].(map[string]any)
	if !ok || len(dependencies) != 0 {
		t.Fatalf("dependencies = %v, want an empty object", manifest["dependencies"])
	}
	permissions, ok := manifest["permissions"].([]any)
	if !ok || len(permissions) != 0 {
		t.Fatalf("permissions = %v, want an empty list", manifest["permissions"])
	}
	configuration, ok := manifest["configuration"].(map[string]any)
	if !ok || len(configuration) != 0 {
		t.Fatalf("configuration = %v, want an empty object", manifest["configuration"])
	}
}

func TestManifest__retentionKeepsSettingsAndDropsPages(t *testing.T) {
	manifest, err := Manifest()
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	retention, ok := manifest["retention"].([]any)
	if !ok || len(retention) != 2 {
		t.Fatalf("retention = %v, want the two declared entries", manifest["retention"])
	}
	entries := map[string]bool{}
	for _, entry := range retention {
		record, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("retention entry = %v, want an object", entry)
		}
		resource, _ := record["resource"].(string)
		keep, _ := record["keep"].(bool)
		entries[resource] = keep
	}
	if keep, declared := entries["pages"]; !declared || keep {
		t.Fatalf("retention = %v, want pages dropped on uninstall", entries)
	}
	if keep, declared := entries["settings"]; !declared || !keep {
		t.Fatalf("retention = %v, want settings kept on uninstall", entries)
	}
}

func TestManifest__contributionsEqualDeclarationJSON(t *testing.T) {
	manifest, err := Manifest()
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	contributions := manifest["contributions"].(map[string]any)
	for _, class := range []string{"pages", "settings"} {
		shipped, err := json.Marshal(contributions[class])
		if err != nil {
			t.Fatalf("encode shipped %q contribution: %v", class, err)
		}
		var shippedValue any
		if err := json.Unmarshal(shipped, &shippedValue); err != nil {
			t.Fatalf("decode shipped %q contribution: %v", class, err)
		}
		var want any
		switch class {
		case "pages":
			want = Declaration().Contributions.Pages
		case "settings":
			want = Declaration().Contributions.Settings
		}
		declared, err := json.Marshal(want)
		if err != nil {
			t.Fatalf("encode declared %q contribution: %v", class, err)
		}
		var declaredValue any
		if err := json.Unmarshal(declared, &declaredValue); err != nil {
			t.Fatalf("decode declared %q contribution: %v", class, err)
		}
		if !reflect.DeepEqual(shippedValue, declaredValue) {
			t.Fatalf("shipped %q contribution = %s, want %s", class, shipped, declared)
		}
	}
}

func TestManifest__roundTripsThroughTheKernelParser(t *testing.T) {
	manifest, err := Manifest()
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	content, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("encode manifest: %v", err)
	}
	declaration, err := extension.Parse(content)
	if err != nil {
		t.Fatalf("kernel rejects the manifest: %v", err)
	}
	if declaration.Identifier != Identifier || declaration.Version != Version || declaration.FrameworkVersion != FrameworkVersion {
		t.Fatalf("parsed identity = %q/%q/%q, want the declaration's", declaration.Identifier, declaration.Version, declaration.FrameworkVersion)
	}
	wantPages, _ := json.Marshal(Declaration().Contributions.Pages)
	gotPages, _ := json.Marshal(declaration.Contributions.Pages)
	if !bytes.Equal(gotPages, wantPages) {
		t.Fatalf("parsed pages = %s, want %s", gotPages, wantPages)
	}
	wantSettings, _ := json.Marshal(Declaration().Contributions.Settings)
	gotSettings, _ := json.Marshal(declaration.Contributions.Settings)
	if !bytes.Equal(gotSettings, wantSettings) {
		t.Fatalf("parsed settings = %s, want %s", gotSettings, wantSettings)
	}
	if len(declaration.Retention) != 2 {
		t.Fatalf("parsed retention = %+v, want the two declared entries", declaration.Retention)
	}
}
