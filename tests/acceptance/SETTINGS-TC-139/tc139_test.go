// Package settingstc139 verifies the settings page as one journey: from the
// start the settings page reads an unwritten maintenance window, the Owner
// saves a legal period and reads it back, a node whose metric sample is missing
// still shows its capacity without inventing usage, and a Member compares the
// visibility rows of the applications it owns and may only see
// (SETTINGS-AC-66, SETTINGS-TC-139).
package settingstc139

import (
	"context"
	"strings"
	"testing"
	"time"

	apiresource "k8s.io/apimachinery/pkg/api/resource"

	"github.com/tsic404/kosd/pkg/identity"

	"github.com/tsic404/kos-settings/pkg/kossettings"
	"github.com/tsic404/kos-settings/tests/acceptance/fixtures"
)

// The two-node cluster the journey reads: node-b is the node whose metric
// sample the source later leaves out.
const (
	nodeA = "node-a"
	nodeB = "node-b"
)

// window is a legal weekly period, the value shape SETTINGS-C-72 settles on.
const window = "Sun 02:00-04:00,Wed 01:00-02:30"

// settingsPage reads the settings page for the session and indexes its
// projected items.
func settingsPage(t *testing.T, shell *fixtures.Shell, session identity.Session) map[string]map[string]any {
	t.Helper()
	return fixtures.ItemsByID(t, fixtures.ReadPage(t, shell, session, kossettings.PageSettings))
}

// itemOf returns one projected item, failing the case when the page lacks it.
func itemOf(t *testing.T, items map[string]map[string]any, id string) map[string]any {
	t.Helper()
	item, found := items[id]
	if !found {
		t.Fatalf("page has no item %q", id)
	}
	return item
}

// objectOf reads one item's projected value as an object.
func objectOf(t *testing.T, items map[string]map[string]any, id string) map[string]any {
	t.Helper()
	value, ok := itemOf(t, items, id)["value"].(map[string]any)
	if !ok {
		t.Fatalf("item %q value = %v, want an object", id, itemOf(t, items, id)["value"])
	}
	return value
}

// rowsOf reads one item's projected value as a list of rows.
func rowsOf(t *testing.T, items map[string]map[string]any, id string) []any {
	t.Helper()
	rows, ok := itemOf(t, items, id)["value"].([]any)
	if !ok {
		t.Fatalf("item %q value = %v, want a row list", id, itemOf(t, items, id)["value"])
	}
	return rows
}

// rowNamed returns the row whose name column equals want.
func rowNamed(t *testing.T, rows []any, want string) map[string]any {
	t.Helper()
	for _, entry := range rows {
		row, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("row = %v, want an object", entry)
		}
		if row["name"] == want {
			return row
		}
	}
	t.Fatalf("no row is named %q: %v", want, rows)
	return nil
}

// quantityOf reads one quantity field of a projected object.
func quantityOf(t *testing.T, object map[string]any, keys ...string) apiresource.Quantity {
	t.Helper()
	text, ok := fixtures.Nested(object, keys...).(string)
	if !ok || text == "" {
		t.Fatalf("%v = %v, want a quantity", keys, fixtures.Nested(object, keys...))
	}
	quantity, err := apiresource.ParseQuantity(text)
	if err != nil {
		t.Fatalf("%v = %q is not a quantity: %v", keys, text, err)
	}
	return quantity
}

// assertQuantity checks one field equals the expected quantity.
func assertQuantity(t *testing.T, object map[string]any, want string, keys ...string) {
	t.Helper()
	expected := apiresource.MustParse(want)
	if actual := quantityOf(t, object, keys...); actual.Cmp(expected) != 0 {
		t.Fatalf("%v = %s, want %s", keys, actual.String(), expected.String())
	}
}

// assertCapacityReadable checks that capacity stays readable from the node
// objects: the cluster total over both nodes and every node's own allocatable
// values, none of them dropped or shown as zero (C-71).
func assertCapacityReadable(t *testing.T, items map[string]map[string]any) {
	t.Helper()
	cluster := objectOf(t, items, kossettings.ClusterAllocatable)
	assertQuantity(t, cluster, "6", "allocatable", "cpu")
	assertQuantity(t, cluster, "12Gi", "allocatable", "memory")

	want := map[string][2]string{
		nodeA: {"4", "8Gi"},
		nodeB: {"2", "4Gi"},
	}
	rows := rowsOf(t, items, kossettings.NodeAllocatable)
	if len(rows) != len(want) {
		t.Fatalf("node capacity reports %d nodes, want %d: %v", len(rows), len(want), rows)
	}
	for _, entry := range rows {
		row, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("node capacity row = %v, want an object", entry)
		}
		name := fixtures.String(row, "name")
		expected, known := want[name]
		if !known {
			t.Fatalf("node capacity reports the unknown node %q: %v", name, rows)
		}
		assertQuantity(t, row, expected[0], "cpu")
		assertQuantity(t, row, expected[1], "memory")
		delete(want, name)
	}
	if len(want) != 0 {
		t.Fatalf("node capacity left the nodes %v unreadable: %v", want, rows)
	}
}

// assertUsageUnavailable checks that a metric item states why it has no
// consumption, names the uncovered node and carries no usage at any level: no
// cluster total, no per-node entry and no quantity (C-71).
func assertUsageUnavailable(t *testing.T, items map[string]map[string]any, id, uncovered string) {
	t.Helper()
	value := objectOf(t, items, id)
	if value["available"] != false {
		t.Fatalf("item %q value = %v, want an unavailable item", id, value)
	}
	reason := fixtures.String(value, "reason")
	if !strings.Contains(reason, uncovered) {
		t.Fatalf("item %q reason = %q, want it to name the uncovered node %q", id, reason, uncovered)
	}
	if key := usageKeyIn(value); key != "" {
		t.Fatalf("unavailable item %q carries the usage field %q: %v", id, key, value)
	}
}

// usageKeyIn returns the first consumption field found anywhere in the value,
// so an unavailable item is judged whatever level it hides usage at.
func usageKeyIn(value any) string {
	switch typed := value.(type) {
	case map[string]any:
		for key, nested := range typed {
			if key == "cpu" || key == "memory" || key == "used" {
				return key
			}
			if found := usageKeyIn(nested); found != "" {
				return found
			}
		}
	case []any:
		for _, nested := range typed {
			if found := usageKeyIn(nested); found != "" {
				return found
			}
		}
	}
	return ""
}

// TestTC139SettingsRowEditMissingSamplesAndReadOnlyRows walks SETTINGS-TC-139 in
// order: the unwritten window, the save and its read-back, the node with a
// missing sample, and the Member's own and others' visibility rows (SETTINGS-AC-66).
func TestTC139SettingsRowEditMissingSamplesAndReadOnlyRows(t *testing.T) {
	cluster := fixtures.ObjectSet(t)
	fixtures.Node(t, cluster, nodeA, "4", "8Gi", true, false, nil)
	fixtures.Node(t, cluster, nodeB, "2", "4Gi", true, false, nil)

	usage := fixtures.NewUsage(
		fixtures.Sample(nodeA, "1", "1Gi"),
		fixtures.Sample(nodeB, "2", "2Gi"),
	)
	values := fixtures.NewValues()
	registry := fixtures.Install(t, fixtures.Product(t, "settings", time.Unix(1, 0)))
	shell := fixtures.NewShellWithUsage(t, registry, cluster, values, usage)

	// From the start the settings page is offered, and its window row reads as
	// unwritten: the database source, no value, the Owner's control-plane write
	// and no read-only reason (C-72, C-73).
	offered := false
	for _, summary := range shell.Pages.List(fixtures.Owner) {
		if summary.ID == kossettings.PageSettings {
			offered = true
		}
	}
	if !offered {
		t.Fatalf("the start offers no settings page: %+v", shell.Pages.List(fixtures.Owner))
	}
	items := settingsPage(t, shell, fixtures.Owner)
	windowItem := itemOf(t, items, kossettings.ClusterMaintenanceWindow)
	if source := fixtures.String(windowItem, "source"); source != "database" {
		t.Fatalf("window source = %q, want database", source)
	}
	if value, _ := windowItem["value"].(string); value != "" {
		t.Fatalf("unwritten window value = %q, want empty", windowItem["value"])
	}
	if reason := fixtures.String(windowItem, "reason"); reason != "" {
		t.Fatalf("the modifiable window row carries the reason %q", reason)
	}
	entry, _ := windowItem["entry"].(map[string]any)
	if entry == nil {
		t.Fatal("the window row carries no modification entry")
	}
	wantPath := "/api/v1/settings/" + kossettings.ClusterMaintenanceWindow
	if entry["method"] != "PUT" || entry["path"] != wantPath {
		t.Fatalf("window entry = %v, want PUT %s", entry, wantPath)
	}

	// A read-only row of the node group stays visible with its reason and
	// carries no entry, so a reader sees the row and why it cannot change it
	// (C-73).
	configuration := itemOf(t, items, kossettings.NodeLevelConfiguration)
	if configuration["entry"] != nil {
		t.Fatalf("the read-only row carries the entry %v", configuration["entry"])
	}
	if reason := fixtures.String(configuration, "reason"); reason != kossettings.NodeConfigurationReason {
		t.Fatalf("the read-only row reason = %q, want %q", reason, kossettings.NodeConfigurationReason)
	}
	if value := objectOf(t, items, kossettings.NodeLevelConfiguration); value["available"] != false {
		t.Fatalf("the read-only row value = %v, want the stated reason", value)
	}

	// The Owner saves a legal weekly period through the control-plane write the
	// row names, and the row reads that value back from the database (C-72).
	if _, failure := shell.Settings.Set(context.Background(), fixtures.Owner, kossettings.ClusterMaintenanceWindow, "", window); failure != nil {
		t.Fatalf("write the maintenance window: %s (%s)", failure.Message, failure.Code)
	}
	items = settingsPage(t, shell, fixtures.Owner)
	if value := fixtures.String(itemOf(t, items, kossettings.ClusterMaintenanceWindow), "value"); value != window {
		t.Fatalf("window value after the save = %q, want %q", value, window)
	}
	if source := fixtures.String(itemOf(t, items, kossettings.ClusterMaintenanceWindow), "source"); source != "database" {
		t.Fatalf("window source after the save = %q, want database", source)
	}

	// The source now covers only node-a: the node group still reads capacity
	// for both nodes and the saved window from the cluster group, while the
	// usage rows state why they are unavailable and name node-b instead of
	// summing the partial sample (C-71, C-73).
	usage.Set(fixtures.Sample(nodeA, "1", "1Gi"))
	items = settingsPage(t, shell, fixtures.Owner)
	if value := fixtures.String(itemOf(t, items, kossettings.ClusterMaintenanceWindow), "value"); value != window {
		t.Fatalf("window value after switching to the node = %q, want the saved %q", value, window)
	}
	assertCapacityReadable(t, items)
	assertUsageUnavailable(t, items, kossettings.ClusterUsage, nodeB)
	assertUsageUnavailable(t, items, kossettings.NodeUsage, nodeB)

	// Both groups stay on the one page read, so a narrow window can return to
	// either group and read the current value (DASH-C-80, C-73).
	for _, id := range []string{
		kossettings.ClusterMaintenanceWindow,
		kossettings.ClusterAllocatable,
		kossettings.NodeAllocatable,
		kossettings.NodeLevelConfiguration,
	} {
		if _, found := items[id]; !found {
			t.Fatalf("the page read dropped the item %q", id)
		}
	}

	// The Member's visibility rows: the application it owns is writable, the
	// application it may only see is visible but read-only, and the application
	// outside its visibility is absent (C-1, KOSD-C-59).
	fixtures.Application(t, cluster, "default", "mine", "member", nil, false)
	fixtures.Application(t, cluster, "default", "shared", "owner", []string{"member"}, false)
	fixtures.Application(t, cluster, "default", "private", "owner", nil, false)

	memberItems := fixtures.ItemsByID(t, fixtures.ReadPage(t, shell, fixtures.Member, kossettings.PageUsers))
	memberVisibility := itemOf(t, memberItems, kossettings.UserAppVisibility)
	if source := fixtures.String(memberVisibility, "source"); source != "object" {
		t.Fatalf("visibility source = %q, want object", source)
	}
	if memberVisibility["entry"] == nil {
		t.Fatal("the member visibility item carries no entry, so no row could be written")
	}
	memberRows := rowsOf(t, memberItems, kossettings.UserAppVisibility)
	if len(memberRows) != 2 {
		t.Fatalf("member visibility rows = %v, want the owned and the named application", memberRows)
	}
	if writable := rowNamed(t, memberRows, "mine")["writable"]; writable != true {
		t.Fatalf("the member's own application row = %v, want it writable", rowNamed(t, memberRows, "mine"))
	}
	shared := rowNamed(t, memberRows, "shared")
	if shared["writable"] != false {
		t.Fatalf("another account's application row = %v, want it visible and read-only", shared)
	}
	if shared["namespace"] != "default" {
		t.Fatalf("the read-only row lost its identity: %v", shared)
	}

	// The Owner writes every row, so the row rule is judged per session rather
	// than inherited from the item (KOSD-C-59).
	ownerRows := rowsOf(t, fixtures.ItemsByID(t, fixtures.ReadPage(t, shell, fixtures.Owner, kossettings.PageUsers)), kossettings.UserAppVisibility)
	if len(ownerRows) != 3 {
		t.Fatalf("owner visibility rows = %v, want every application the cluster holds", ownerRows)
	}
	for _, entry := range ownerRows {
		row, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("owner visibility row = %v, want an object", entry)
		}
		if row["writable"] != true {
			t.Fatalf("owner visibility row = %v, want every row writable", row)
		}
	}
}
