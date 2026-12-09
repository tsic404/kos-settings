package integration

import (
	"testing"
	"time"

	"github.com/tsic404/kosd/pkg/identity"
	"github.com/tsic404/kosd/pkg/write"

	"github.com/tsic404/kos-settings/pkg/kossettings"
	"github.com/tsic404/kos-settings/tests/integration/fixtures"
)

// projectionShell installs the product's real package and returns the page
// shell over one node object, so the projection cases judge the same
// declarations the package carries.
func projectionShell(t *testing.T) *fixtures.Shell {
	t.Helper()
	cluster := fixtures.ObjectSet(t)
	fixtures.Node(t, cluster, "node-a", "4", "8Gi", true, false, map[string]string{
		"node-role.kubernetes.io/worker": "",
	})
	roster := fixtures.NewRoster(
		identity.Account{Username: "owner", Role: write.RoleOwner},
		identity.Account{Username: "member", Role: write.RoleMember},
		identity.Account{Username: "guest", Role: write.RoleGuest},
	)
	return fixtures.NewShell(t, install(t, settingsPackage(t, time.Unix(1, 0))), cluster, fixtures.NewValues(), roster)
}

// TestPageProjection__OwnerSeesMaintenanceActionsAndMemberSeesNone checks the
// shell-side role trimming the browser relies on: the Owner's page carries the
// three maintenance writes and the Member's page carries none, while both read
// the same twenty items with no modification entry for the Member (KOSD-C-59).
func TestPageProjection__OwnerSeesMaintenanceActionsAndMemberSeesNone(t *testing.T) {
	shell := projectionShell(t)

	owner := fixtures.ReadPage(t, shell, fixtures.Owner, kossettings.PageSettings)
	if len(owner.Items) != len(fixtures.SettingsPageItems) {
		t.Fatalf("owner page has %d items, want %d", len(owner.Items), len(fixtures.SettingsPageItems))
	}
	actions := map[string]bool{}
	for _, action := range owner.Actions {
		actions[action.ID] = true
	}
	for _, id := range []string{
		kossettings.ActionSetMaintenanceWindow,
		kossettings.ActionStartMaintenance,
		kossettings.ActionRestoreMaintenance,
	} {
		if !actions[id] {
			t.Fatalf("owner actions = %v, want %q", actions, id)
		}
	}

	member := fixtures.ReadPage(t, shell, fixtures.Member, kossettings.PageSettings)
	if len(member.Items) != len(fixtures.SettingsPageItems) {
		t.Fatalf("member page has %d items, want the same %d", len(member.Items), len(fixtures.SettingsPageItems))
	}
	if len(member.Actions) != 0 {
		t.Fatalf("member actions = %v, want none (KOSD-C-59)", member.Actions)
	}
	for _, item := range member.Items {
		if item.Entry != nil {
			t.Fatalf("member item %q carries the entry %+v, want none", item.ID, item.Entry)
		}
	}
}

// TestSettingsPage__TwentyItemsCarryContractSourcesAndEntryRule checks the
// frozen SETTINGS-C-36 list through the real projection: each item has one
// source type, a fact has a reason and no entry, and the policy item has the
// declared control-plane write.
func TestSettingsPage__TwentyItemsCarryContractSourcesAndEntryRule(t *testing.T) {
	shell := projectionShell(t)
	items := fixtures.ItemsByID(t, fixtures.ReadPage(t, shell, fixtures.Owner, kossettings.PageSettings))
	if len(items) != len(fixtures.SettingsPageItems) {
		t.Fatalf("page renders %d items, want the %d the contract declares", len(items), len(fixtures.SettingsPageItems))
	}
	for _, expected := range fixtures.SettingsPageItems {
		item, found := items[expected.ID]
		if !found {
			t.Fatalf("item %q is missing from the page", expected.ID)
		}
		if source := fixtures.String(item, "source"); source != expected.Source {
			t.Fatalf("item %q source = %q, want %q", expected.ID, source, expected.Source)
		}
		entry, hasEntry := item["entry"].(map[string]any)
		reason := fixtures.String(item, "reason")
		switch {
		case expected.Modifiable && !hasEntry:
			t.Fatalf("modifiable item %q has no entry", expected.ID)
		case expected.Modifiable && reason != "":
			t.Fatalf("modifiable item %q carries the refusal reason %q", expected.ID, reason)
		case !expected.Modifiable && hasEntry:
			t.Fatalf("fact item %q carries the entry %v", expected.ID, entry)
		case !expected.Modifiable && reason == "":
			t.Fatalf("fact item %q has no entry and no reason", expected.ID)
		}
	}
	window := items[kossettings.ClusterMaintenanceWindow]["entry"].(map[string]any)
	wantPath := "/api/v1/settings/" + kossettings.ClusterMaintenanceWindow
	if window["method"] != "PUT" || window["path"] != wantPath {
		t.Fatalf("window entry = %v, want PUT %s", window, wantPath)
	}
	if reason := fixtures.String(items[kossettings.NodeLevelConfiguration], "reason"); reason != kossettings.NodeConfigurationReason {
		t.Fatalf("node-level configuration reason = %q, want the declared reason", reason)
	}
}
