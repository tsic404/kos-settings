package kossettings

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/tsic404/kosd/pkg/controlplane"
	"github.com/tsic404/kosd/pkg/extension"
	"github.com/tsic404/kosd/pkg/identity"
	"github.com/tsic404/kosd/pkg/write"
)

var (
	ownerSession  = identity.Session{Username: "owner", Role: write.RoleOwner}
	memberSession = identity.Session{Username: "member", Role: write.RoleMember}
	guestSession  = identity.Session{Username: "guest", Role: write.RoleGuest}
)

func TestUsers__memberListStatesDatabaseUnavailableReason(t *testing.T) {
	cases := []struct {
		name    string
		members MemberSource
	}{
		{name: "no member source", members: nil},
		{name: "database failure", members: &fakeMemberSource{err: errors.New("database down")}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			readings := &Readings{Members: test.members}
			assertUnavailableValue(t, mustRead(t, readings, ownerSession, UserMembersAndRoles), DatabaseUnavailableReason)
		})
	}
}

func TestUsers__memberListReportsSortedAccountsWithRoleAndDisabled(t *testing.T) {
	readings := &Readings{Members: &fakeMemberSource{accounts: []identity.Account{
		{Username: "member", Role: write.RoleMember},
		{Username: "owner", Role: write.RoleOwner},
		{Username: "guest", Role: write.RoleGuest, Disabled: true},
	}}}

	rows := rowsOf(t, mustRead(t, readings, ownerSession, UserMembersAndRoles))
	if got := namesOf(rows, "username"); !slices.Equal(got, []string{"guest", "member", "owner"}) {
		t.Fatalf("members = %v, want username order", got)
	}
	if rows[0]["role"] != "Guest" || rows[0]["disabled"] != true {
		t.Fatalf("guest row = %v, want the Guest role and the disabled state", rows[0])
	}
	if rows[1]["role"] != "Member" {
		t.Fatalf("member row = %v, want the Member role", rows[1])
	}
	if rows[2]["role"] != "Owner" {
		t.Fatalf("owner row = %v, want the Owner role", rows[2])
	}
	if _, present := rows[1]["disabled"]; present {
		t.Fatalf("enabled member row carries disabled: %v", rows[1])
	}
}

func TestUsers__appVisibilityFiltersBySessionAndMarksWritable(t *testing.T) {
	cluster := newCluster(t)
	addApplication(t, cluster, "default", "shared", "other", "", []string{"member", "guest"}, false, nil)
	addApplication(t, cluster, "default", "mine", "member", "", nil, false, nil)
	addApplication(t, cluster, "default", "public", "other", "", nil, true, nil)
	addApplication(t, cluster, "team", "visible", "other", "", []string{"member"}, false, nil)
	readings := &Readings{Dynamic: cluster}

	ownerRows := rowsOf(t, mustRead(t, readings, ownerSession, UserAppVisibility))
	if got := namesOf(ownerRows, "name"); !slices.Equal(got, []string{"mine", "public", "shared", "visible"}) {
		t.Fatalf("owner visibility = %v, want every application sorted by namespace and name", got)
	}
	for _, row := range ownerRows {
		if row["writable"] != true {
			t.Fatalf("owner row = %v, want every row writable", row)
		}
	}
	sharedMembers, _ := ownerRows[2]["members"].([]any)
	if !slices.Equal(sharedMembers, []any{"guest", "member"}) {
		t.Fatalf("shared members = %v, want the sorted member list", ownerRows[2]["members"])
	}

	memberRows := rowsOf(t, mustRead(t, readings, memberSession, UserAppVisibility))
	if got := namesOf(memberRows, "name"); !slices.Equal(got, []string{"mine", "shared", "visible"}) {
		t.Fatalf("member visibility = %v, want the owned and named applications", got)
	}
	writable := map[string]any{}
	for _, row := range memberRows {
		writable[row["name"].(string)] = row["writable"]
	}
	if writable["mine"] != true {
		t.Fatalf("member's own row = %v, want writable", writable)
	}
	if writable["shared"] != false || writable["visible"] != false {
		t.Fatalf("member rows = %v, want another account's applications read-only", writable)
	}

	guestRows := rowsOf(t, mustRead(t, readings, guestSession, UserAppVisibility))
	if got := namesOf(guestRows, "name"); !slices.Equal(got, []string{"public"}) {
		t.Fatalf("guest visibility = %v, want only the guest-visible application", got)
	}
	if guestRows[0]["writable"] != false {
		t.Fatalf("guest row = %v, want read-only", guestRows[0])
	}
}

func TestUsers__appVisibilityFailsOnMalformedApplication(t *testing.T) {
	cluster := newCluster(t)
	addObject(t, cluster, kernelGVR(t, "Application"), "default", map[string]any{
		"apiVersion": "kos.tsic.top/v1beta1",
		"kind":       "Application",
		"metadata":   map[string]any{"name": "broken", "namespace": "default"},
		"spec":       "not-an-object",
	})
	readings := &Readings{Dynamic: cluster}

	_, failure := readings.Read(context.Background(), ownerSession, extension.PageItem{ID: UserAppVisibility})
	if failure == nil {
		t.Fatal("malformed application read succeeded")
	}
	if failure.Code != controlplane.CodeInternal || !strings.Contains(failure.Message, "broken") {
		t.Fatalf("failure = %+v, want an internal failure naming the object", failure)
	}
}

func TestUsers__appAndVolumeOwnersReportSortedOwnership(t *testing.T) {
	cluster := newCluster(t)
	addApplication(t, cluster, "team", "shop", "member", "", nil, false, nil)
	addApplication(t, cluster, "default", "blog", "owner", "", nil, false, nil)
	addVolume(t, cluster, "other", "logs", "member", "shared", "", "standard")
	addVolume(t, cluster, "default", "data", "owner", "node-local", "node-a", "standard")
	readings := &Readings{Dynamic: cluster}

	ownerRows := rowsOf(t, mustRead(t, readings, ownerSession, UserAppAndVolumeOwners))
	wantOwner := []struct {
		kind, namespace, name, owner string
	}{
		{"Application", "default", "blog", "owner"},
		{"Application", "team", "shop", "member"},
		{"Volume", "default", "data", "owner"},
		{"Volume", "other", "logs", "member"},
	}
	if len(ownerRows) != len(wantOwner) {
		t.Fatalf("owned rows = %v, want %v", ownerRows, wantOwner)
	}
	for index, want := range wantOwner {
		row := ownerRows[index]
		if row["kind"] != want.kind || row["namespace"] != want.namespace || row["name"] != want.name || row["owner"] != want.owner {
			t.Fatalf("row %d = %v, want %+v", index, row, want)
		}
	}

	// A member sees the application it owns and every volume: the volume
	// visibility rule admits every signed-in role.
	memberRows := rowsOf(t, mustRead(t, readings, memberSession, UserAppAndVolumeOwners))
	if len(memberRows) != 3 {
		t.Fatalf("member owned rows = %v, want its application and the volumes", memberRows)
	}
	if memberRows[0]["kind"] != "Application" || memberRows[0]["name"] != "shop" {
		t.Fatalf("member application row = %v, want team/shop", memberRows[0])
	}
	if memberRows[1]["kind"] != "Volume" || memberRows[2]["kind"] != "Volume" {
		t.Fatalf("member rows = %v, want both volumes after the application", memberRows)
	}
}

func TestUsers__objectOwnerRejectsUnknownKind(t *testing.T) {
	_, failure := objectOwner(unstructured.Unstructured{}, "Endpoint")
	if failure == nil {
		t.Fatal("unknown kind owner read succeeded")
	}
	if failure.Code != controlplane.CodeInternal {
		t.Fatalf("failure code = %q, want %q", failure.Code, controlplane.CodeInternal)
	}
}

func TestUsers__objectOwnerRejectsMalformedObject(t *testing.T) {
	object := unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "kos.tsic.top/v1beta1",
		"kind":       "Application",
		"metadata":   map[string]any{"name": "broken", "namespace": "default"},
		"spec":       "not-an-object",
	}}
	_, failure := objectOwner(object, "Application")
	if failure == nil {
		t.Fatal("malformed owner read succeeded")
	}
	if failure.Code != controlplane.CodeInternal || !strings.Contains(failure.Message, "broken") {
		t.Fatalf("failure = %+v, want an internal failure naming the object", failure)
	}
}

// TestUsers__objectItemsFollowObjectsWhileMemberListFollowsDatabase checks the
// two sources do not move each other (SETTINGS-C-1, KOSD-C-53): after
// rewriting an application's visibility and owner and adding an object, the
// two object items change and the member list stays byte-identical; after
// adding an account, the member item changes while both object projections stay
// unchanged.
func TestUsers__objectItemsFollowObjectsWhileMemberListFollowsDatabase(t *testing.T) {
	cluster := newCluster(t)
	addApplication(t, cluster, "default", "shop", "owner", "", []string{"member"}, false, nil)
	addVolume(t, cluster, "default", "data", "owner", "node-local", "", "")
	roster := &fakeMemberSource{accounts: []identity.Account{
		{Username: "owner", Role: write.RoleOwner},
		{Username: "member", Role: write.RoleMember},
	}}
	readings := &Readings{Dynamic: cluster, Members: roster}

	beforeVisibility := projected(t, mustRead(t, readings, ownerSession, UserAppVisibility))
	beforeOwners := projected(t, mustRead(t, readings, ownerSession, UserAppAndVolumeOwners))
	beforeMembers := projected(t, mustRead(t, readings, ownerSession, UserMembersAndRoles))

	updateApplicationSpec(t, cluster, "default", "shop", func(spec map[string]any) {
		spec["visibility"] = map[string]any{"members": []any{"member", "guest"}, "allowGuests": true}
		spec["owner"] = "member"
	})
	addApplication(t, cluster, "default", "blog", "owner", "", nil, false, nil)
	addVolume(t, cluster, "default", "backup", "member", "node-local", "", "")

	afterObjectVisibility := projected(t, mustRead(t, readings, ownerSession, UserAppVisibility))
	afterObjectOwners := projected(t, mustRead(t, readings, ownerSession, UserAppAndVolumeOwners))
	afterObjectMembers := projected(t, mustRead(t, readings, ownerSession, UserMembersAndRoles))

	if reflect.DeepEqual(beforeVisibility, afterObjectVisibility) {
		t.Fatalf("visibility = %v, want it to follow the application object", afterObjectVisibility)
	}
	if reflect.DeepEqual(beforeOwners, afterObjectOwners) {
		t.Fatalf("ownership = %v, want it to follow the owned objects", afterObjectOwners)
	}
	if !reflect.DeepEqual(beforeMembers, afterObjectMembers) {
		t.Fatalf("member list moved with the objects: %v, want %v", afterObjectMembers, beforeMembers)
	}

	// The whole-projection comparison above cannot tell a rewritten shop row
	// from an added row that left shop untouched, so judge the changed identity
	// itself and the added rows by name (SETTINGS-C-1, KOSD-C-59/60).
	shopVisibility := rowField(t, rowsOf(t, afterObjectVisibility), "name", "shop")
	if members, _ := shopVisibility["members"].([]any); !slices.Equal(members, []any{"guest", "member"}) {
		t.Fatalf("shop visibility members = %v, want the rewritten list", shopVisibility["members"])
	}
	if shopVisibility["allowGuests"] != true {
		t.Fatalf("shop visibility = %v, want guests allowed", shopVisibility)
	}
	ownersAfter := rowsOf(t, afterObjectOwners)
	if len(ownersAfter) != 4 {
		t.Fatalf("owner rows = %v, want the two original rows and the two added ones", ownersAfter)
	}
	if owner := rowOfKind(t, ownersAfter, "Application", "shop")["owner"]; owner != "member" {
		t.Fatalf("shop owner = %v, want the transferred account", owner)
	}
	if owner := rowOfKind(t, ownersAfter, "Application", "blog")["owner"]; owner != "owner" {
		t.Fatalf("blog owner = %v, want the added application's owner", owner)
	}
	if owner := rowOfKind(t, ownersAfter, "Volume", "backup")["owner"]; owner != "member" {
		t.Fatalf("backup owner = %v, want the added volume's owner", owner)
	}

	roster.accounts = append(roster.accounts, identity.Account{Username: "auditor", Role: write.RoleGuest})

	afterDatabaseVisibility := projected(t, mustRead(t, readings, ownerSession, UserAppVisibility))
	afterDatabaseOwners := projected(t, mustRead(t, readings, ownerSession, UserAppAndVolumeOwners))
	afterDatabaseMembers := projected(t, mustRead(t, readings, ownerSession, UserMembersAndRoles))

	if reflect.DeepEqual(afterObjectMembers, afterDatabaseMembers) {
		t.Fatalf("member list = %v, want it to follow the database", afterDatabaseMembers)
	}
	if !reflect.DeepEqual(afterObjectVisibility, afterDatabaseVisibility) {
		t.Fatalf("visibility moved with the database: %v, want %v", afterDatabaseVisibility, afterObjectVisibility)
	}
	if !reflect.DeepEqual(afterObjectOwners, afterDatabaseOwners) {
		t.Fatalf("ownership moved with the database: %v, want %v", afterDatabaseOwners, afterObjectOwners)
	}

	// The added account is the row the database change must surface, by name.
	auditor := rowField(t, rowsOf(t, afterDatabaseMembers), "username", "auditor")
	if auditor["role"] != "Guest" {
		t.Fatalf("auditor row = %v, want the added account with its role", auditor)
	}
}

// rowField returns the row whose field equals value.
func rowField(t *testing.T, rows []map[string]any, field, value string) map[string]any {
	t.Helper()
	for _, row := range rows {
		if row[field] == value {
			return row
		}
	}
	t.Fatalf("rows %v carry no row with %s=%q", rows, field, value)
	return nil
}

// rowOfKind returns the owned-object row of one kind and name.
func rowOfKind(t *testing.T, rows []map[string]any, kind, name string) map[string]any {
	t.Helper()
	for _, row := range rows {
		if row["kind"] == kind && row["name"] == name {
			return row
		}
	}
	t.Fatalf("rows %v carry no %s %q", rows, kind, name)
	return nil
}
