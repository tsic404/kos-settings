package integration

import (
	"strings"
	"testing"

	"github.com/tsic404/kosd/pkg/controlplane"
	"github.com/tsic404/kosd/pkg/identity"
	"github.com/tsic404/kosd/pkg/write"

	"github.com/tsic404/kos-settings/pkg/kossettings"
	"github.com/tsic404/kos-settings/tests/integration/fixtures"
)

// TestMaintenanceWindow__OwnerWriteReadsBackOnTheSameDatabaseRow checks the
// declared entry's write through the settings domain: after the PUT the same
// page row reads the new value and the database source (SETTINGS-C-72,
// SETTINGS-C-73).
func TestMaintenanceWindow__OwnerWriteReadsBackOnTheSameDatabaseRow(t *testing.T) {
	shell := projectionShell(t)
	items := fixtures.ItemsByID(t, fixtures.ReadPage(t, shell, fixtures.Owner, kossettings.PageSettings))
	if value := fixtures.String(items[kossettings.ClusterMaintenanceWindow], "value"); value != "" {
		t.Fatalf("unwritten window = %q, want empty", value)
	}

	if _, failure := shell.Settings.Set(t.Context(), fixtures.Owner, kossettings.ClusterMaintenanceWindow, "", windowValue); failure != nil {
		t.Fatalf("write the maintenance window: %s (%s)", failure.Message, failure.Code)
	}
	items = fixtures.ItemsByID(t, fixtures.ReadPage(t, shell, fixtures.Owner, kossettings.PageSettings))
	if value := fixtures.String(items[kossettings.ClusterMaintenanceWindow], "value"); value != windowValue {
		t.Fatalf("window after the save = %q, want %q", value, windowValue)
	}
	if source := fixtures.String(items[kossettings.ClusterMaintenanceWindow], "source"); source != "database" {
		t.Fatalf("window source after the save = %q, want database", source)
	}
}

// TestMaintenanceWindow__GuestWriteLeavesStoredRowAndStatesReason checks the
// refusal the settings domain actually applies: a Guest may not write a
// user-scoped editable setting, the refusal states its reason, and the stored
// row keeps its old value (KOSD-C-59, SETTINGS-C-72).
func TestMaintenanceWindow__GuestWriteLeavesStoredRowAndStatesReason(t *testing.T) {
	shell := projectionShell(t)
	if _, failure := shell.Settings.Set(t.Context(), fixtures.Owner, kossettings.ClusterMaintenanceWindow, "", windowValue); failure != nil {
		t.Fatalf("write the maintenance window: %s (%s)", failure.Message, failure.Code)
	}

	_, failure := shell.Settings.Set(t.Context(), fixtures.Guest, kossettings.ClusterMaintenanceWindow, "", otherWindow)
	if failure == nil {
		t.Fatal("a guest's window write was accepted, want a refusal")
	}
	if failure.Code != controlplane.CodePermissionDenied {
		t.Fatalf("refusal code = %q, want %q", failure.Code, controlplane.CodePermissionDenied)
	}
	if !strings.Contains(failure.Message, "只读") {
		t.Fatalf("refusal reason = %q, want the read-only reason", failure.Message)
	}
	items := fixtures.ItemsByID(t, fixtures.ReadPage(t, shell, fixtures.Owner, kossettings.PageSettings))
	if value := fixtures.String(items[kossettings.ClusterMaintenanceWindow], "value"); value != windowValue {
		t.Fatalf("stored window after the refusal = %q, want the old %q", value, windowValue)
	}
}

// TestUserPage__DatabaseOutageKeepsObjectSourcesReadable checks the database
// source's failure shape on the page: the member item states the outage while
// the object-source rows stay readable, and the accounts return when the
// database answers again (SETTINGS-C-1, KOSD-C-61).
func TestUserPage__DatabaseOutageKeepsObjectSourcesReadable(t *testing.T) {
	cluster := fixtures.ObjectSet(t)
	fixtures.Application(t, cluster, applicationNS, ownedApp, "owner", nil, false)
	fixtures.Volume(t, cluster, applicationNS, volumeDataName, "owner")
	roster := fixtures.NewRoster(
		identity.Account{Username: "owner", Role: write.RoleOwner},
		identity.Account{Username: "member", Role: write.RoleMember},
	)
	shell := fixtures.NewShell(t, install(t, settingsPackage(t, fixedCreated())), cluster, fixtures.NewValues(), roster)

	roster.Down()
	items := fixtures.ItemsByID(t, fixtures.ReadPage(t, shell, fixtures.Owner, kossettings.PageUsers))
	members, ok := items[kossettings.UserMembersAndRoles]["value"].(map[string]any)
	if !ok || members["available"] != false {
		t.Fatalf("member item while the database is down = %v, want an unavailable record", items[kossettings.UserMembersAndRoles]["value"])
	}
	if reason, _ := members["reason"].(string); !strings.Contains(reason, "数据库") {
		t.Fatalf("member item reason = %q, want the database outage named", reason)
	}
	if rows := userValueList(t, items, kossettings.UserAppVisibility); len(rows) != 1 {
		t.Fatalf("visibility rows while the database is down = %v, want the object row", rows)
	}
	if rows := userValueList(t, items, kossettings.UserAppAndVolumeOwners); len(rows) != 2 {
		t.Fatalf("owner rows while the database is down = %v, want the application and the volume", rows)
	}

	roster.Up()
	items = fixtures.ItemsByID(t, fixtures.ReadPage(t, shell, fixtures.Owner, kossettings.PageUsers))
	if rows := userValueList(t, items, kossettings.UserMembersAndRoles); len(rows) != 2 {
		t.Fatalf("member rows after recovery = %v, want the two accounts", rows)
	}
}

// TestUserPage__MemberAndGuestRowsFollowOwnerAndVisibility checks the row-level
// writability the browser draws its entries from: a Member writes only the
// application it owns, a Guest writes none, and an application outside the
// session's visibility is absent (KOSD-C-59).
func TestUserPage__MemberAndGuestRowsFollowOwnerAndVisibility(t *testing.T) {
	cluster := fixtures.ObjectSet(t)
	fixtures.Application(t, cluster, applicationNS, ownedApp, "member", nil, false)
	fixtures.Application(t, cluster, applicationNS, sharedApp, "owner", []string{"member"}, false)
	fixtures.Application(t, cluster, applicationNS, privateApp, "owner", nil, false)
	fixtures.Application(t, cluster, applicationNS, "open", "owner", nil, true)
	fixtures.Volume(t, cluster, applicationNS, volumeDataName, "owner")
	roster := fixtures.NewRoster(
		identity.Account{Username: "owner", Role: write.RoleOwner},
		identity.Account{Username: "member", Role: write.RoleMember},
		identity.Account{Username: "guest", Role: write.RoleGuest},
	)
	shell := fixtures.NewShell(t, install(t, settingsPackage(t, fixedCreated())), cluster, fixtures.NewValues(), roster)

	// The Member page shell must itself carry the one write the Member may
	// submit and withhold the two Owner-only entries, not merely mark rows
	// read-only: check the action set and both item entries directly.
	memberPage := fixtures.ReadPage(t, shell, fixtures.Member, kossettings.PageUsers)
	wantPath := "/api/v1/resources/Application/{name}?namespace={namespace}"
	if len(memberPage.Actions) != 1 {
		t.Fatalf("member page actions = %+v, want only the visibility write", memberPage.Actions)
	}
	visibilityAction := memberPage.Actions[0]
	if visibilityAction.ID != kossettings.ActionSetAppVisibility ||
		visibilityAction.Entry.Method != "PUT" || visibilityAction.Entry.Path != wantPath {
		t.Fatalf("member action = %+v, want %s PUT %s", visibilityAction, kossettings.ActionSetAppVisibility, wantPath)
	}
	visibilityItem := fixtures.ItemOf(t, memberPage, kossettings.UserAppVisibility)
	if visibilityItem.Entry == nil || visibilityItem.Entry.Method != "PUT" || visibilityItem.Entry.Path != wantPath {
		t.Fatalf("member visibility entry = %+v, want PUT %s", visibilityItem.Entry, wantPath)
	}
	for _, id := range []string{kossettings.UserMembersAndRoles, kossettings.UserAppAndVolumeOwners} {
		if entry := fixtures.ItemOf(t, memberPage, id).Entry; entry != nil {
			t.Fatalf("member item %q carries the Owner-only entry %+v", id, entry)
		}
	}

	memberRows := fixtures.ItemsByID(t, fixtures.ReadPage(t, shell, fixtures.Member, kossettings.PageUsers))
	visible := userValueList(t, memberRows, kossettings.UserAppVisibility)
	if len(visible) != 2 {
		t.Fatalf("member visibility rows = %v, want the owned and the named application", visible)
	}
	if row := rowNamed(t, visible, ownedApp); row["writable"] != true {
		t.Fatalf("owned row = %v, want writable", row)
	}
	if row := rowNamed(t, visible, sharedApp); row["writable"] != false || row["namespace"] != applicationNS {
		t.Fatalf("shared row = %v, want a readable read-only row", row)
	}
	if rowNamedOrNil(visible, privateApp) != nil {
		t.Fatalf("member reads the invisible application: %v", visible)
	}

	guestRows := fixtures.ItemsByID(t, fixtures.ReadPage(t, shell, fixtures.Guest, kossettings.PageUsers))
	guestVisible := userValueList(t, guestRows, kossettings.UserAppVisibility)
	if len(guestVisible) != 1 || fixtures.String(guestVisible[0], "name") != "open" {
		t.Fatalf("guest visibility rows = %v, want only the guest-visible application", guestVisible)
	}
	if guestVisible[0]["writable"] != false {
		t.Fatalf("guest row = %v, want read-only", guestVisible[0])
	}
}
