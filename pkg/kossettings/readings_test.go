package kossettings

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiresource "k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"

	"github.com/tsic404/kosd/api"
	"github.com/tsic404/kosd/pkg/controlplane"
	"github.com/tsic404/kosd/pkg/extension"
	"github.com/tsic404/kosd/pkg/identity"
	"github.com/tsic404/kosd/pkg/settings"
	"github.com/tsic404/kosd/pkg/write"
)

func mustRead(t *testing.T, readings *Readings, session identity.Session, id string) any {
	t.Helper()
	reading, failure := readings.Read(context.Background(), session, extension.PageItem{ID: id})
	if failure != nil {
		t.Fatalf("read item %q: %s (%s)", id, failure.Message, failure.Code)
	}
	return reading.Value
}

// projected renders a value the way the control-plane API serializes it, so a
// test judges the JSON shape a browser receives.
func projected(t *testing.T, value any) any {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode value: %v", err)
	}
	var decoded any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode value: %v", err)
	}
	return decoded
}

func objectOf(t *testing.T, value any) map[string]any {
	t.Helper()
	object, ok := projected(t, value).(map[string]any)
	if !ok {
		t.Fatalf("value = %v, want an object", value)
	}
	return object
}

func rowsOf(t *testing.T, value any) []map[string]any {
	t.Helper()
	rows, ok := projected(t, value).([]any)
	if !ok {
		t.Fatalf("value = %v, want a row list", value)
	}
	result := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		entry, ok := row.(map[string]any)
		if !ok {
			t.Fatalf("row = %v, want an object", row)
		}
		result = append(result, entry)
	}
	return result
}

func namesOf(rows []map[string]any, field string) []string {
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		name, _ := row[field].(string)
		names = append(names, name)
	}
	return names
}

func quantityOf(t *testing.T, object map[string]any, keys ...string) apiresource.Quantity {
	t.Helper()
	var current any = object
	for _, key := range keys {
		record, ok := current.(map[string]any)
		if !ok {
			t.Fatalf("%v = %v, want a nested object", keys, current)
		}
		current = record[key]
	}
	text, ok := current.(string)
	if !ok || text == "" {
		t.Fatalf("%v = %v, want a quantity string", keys, current)
	}
	quantity, err := apiresource.ParseQuantity(text)
	if err != nil {
		t.Fatalf("%v = %q is not a quantity: %v", keys, text, err)
	}
	return quantity
}

func assertQuantity(t *testing.T, object map[string]any, want string, keys ...string) {
	t.Helper()
	expected := apiresource.MustParse(want)
	if actual := quantityOf(t, object, keys...); actual.Cmp(expected) != 0 {
		t.Fatalf("%v = %s, want %s", keys, actual.String(), expected.String())
	}
}

func assertUnavailableValue(t *testing.T, value any, reason string) map[string]any {
	t.Helper()
	object := objectOf(t, value)
	if object["available"] != false {
		t.Fatalf("value = %v, want available=false", object)
	}
	text, _ := object["reason"].(string)
	if text == "" {
		t.Fatalf("value = %v, want a reason", object)
	}
	if reason != "" && !strings.Contains(text, reason) {
		t.Fatalf("reason = %q, want it to contain %q", text, reason)
	}
	for _, field := range []string{"used", "nodes", "cpu", "memory"} {
		if _, present := object[field]; present {
			t.Fatalf("unavailable value carries %q: %v", field, object)
		}
	}
	return object
}

func TestReadings__clusterNodesReportSortedNamesAndRoles(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{
		Name: "node-b", CPU: "2", Memory: "4Gi", Ready: true,
		Labels: map[string]string{
			"node-role.kubernetes.io/worker":        "",
			"node-role.kubernetes.io/control-plane": "",
			"example.com/unrelated":                 "yes",
		},
	})
	addNode(t, cluster, nodeSpec{
		Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true,
		Labels: map[string]string{
			"node-role.kubernetes.io/worker": "",
			"node-role.kubernetes.io/":       "",
		},
	})
	readings := &Readings{Dynamic: cluster}

	value := mustRead(t, readings, identity.Session{}, ClusterNodesAndRoles)
	rows := rowsOf(t, value)
	if got := namesOf(rows, "name"); !slices.Equal(got, []string{"node-a", "node-b"}) {
		t.Fatalf("nodes = %v, want name order node-a, node-b", got)
	}
	if roles, _ := rows[0]["roles"].([]any); !slices.Equal(roles, []any{"worker"}) {
		t.Fatalf("node-a roles = %v, want [worker]", rows[0]["roles"])
	}
	if roles, _ := rows[1]["roles"].([]any); !slices.Equal(roles, []any{"control-plane", "worker"}) {
		t.Fatalf("node-b roles = %v, want sorted [control-plane worker]", rows[1]["roles"])
	}
}

func TestReadings__systemComponentsReportSortedPhaseAndHealth(t *testing.T) {
	cluster := newCluster(t)
	addComponent(t, cluster, "secondary", "Pending", "Degraded")
	addComponent(t, cluster, "primary", "Running", "Healthy")
	readings := &Readings{Dynamic: cluster}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, ClusterSystemComponents))
	if got := namesOf(rows, "name"); !slices.Equal(got, []string{"primary", "secondary"}) {
		t.Fatalf("components = %v, want name order", got)
	}
	if rows[0]["phase"] != "Running" || rows[0]["health"] != "Healthy" {
		t.Fatalf("primary component = %v, want Running/Healthy", rows[0])
	}
	if rows[1]["phase"] != "Pending" || rows[1]["health"] != "Degraded" {
		t.Fatalf("secondary component = %v, want Pending/Degraded", rows[1])
	}
}

func TestReadings__providersReportSortedCapabilitiesAndStorageClasses(t *testing.T) {
	cluster := newCluster(t)
	addProvider(t, cluster, providerSpec{
		Name: "standard", Version: "2.1.0", Health: "Healthy",
		StorageClasses: []string{"fast", "slow"},
		Capabilities: []map[string]any{
			{"name": "network.overlay", "version": "1"},
			{"name": "storage.block", "version": "2"},
		},
	})
	addProvider(t, cluster, providerSpec{Name: "backup", Version: "0.9", Health: "Degraded"})
	readings := &Readings{Dynamic: cluster}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, ClusterNetworkAndStorage))
	if got := namesOf(rows, "name"); !slices.Equal(got, []string{"backup", "standard"}) {
		t.Fatalf("providers = %v, want name order", got)
	}
	if rows[0]["version"] != "0.9" || rows[0]["health"] != "Degraded" {
		t.Fatalf("backup provider = %v, want its version and health", rows[0])
	}
	if capabilities, _ := rows[1]["capabilities"].([]any); !slices.Equal(capabilities, []any{"network.overlay@1", "storage.block@2"}) {
		t.Fatalf("standard capabilities = %v, want name@version list", rows[1]["capabilities"])
	}
	if classes, _ := rows[1]["storageClasses"].([]any); !slices.Equal(classes, []any{"fast", "slow"}) {
		t.Fatalf("standard storage classes = %v, want the declared list", rows[1]["storageClasses"])
	}
}

func TestReadings__clusterVersionsReportPerNodeAndDistinctSorted(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "1", Memory: "1Gi", Ready: true, Version: "v1.38.0"})
	addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "1", Memory: "1Gi", Ready: true, Version: "v1.37.0"})
	addNode(t, cluster, nodeSpec{Name: "node-c", CPU: "1", Memory: "1Gi", Ready: true, Version: "v1.38.0"})
	addNode(t, cluster, nodeSpec{Name: "node-d", CPU: "1", Memory: "1Gi", Ready: true, NoVersion: true})
	readings := &Readings{Dynamic: cluster}

	value := objectOf(t, mustRead(t, readings, identity.Session{}, ClusterVersion))
	versions, _ := value["versions"].([]any)
	if !slices.Equal(versions, []any{"v1.37.0", "v1.38.0"}) {
		t.Fatalf("versions = %v, want the distinct set sorted", value["versions"])
	}
	nodes, _ := value["nodes"].([]any)
	if len(nodes) != 4 {
		t.Fatalf("per-node versions = %v, want every node", value["nodes"])
	}
	want := map[string]string{"node-a": "v1.38.0", "node-b": "v1.37.0", "node-c": "v1.38.0", "node-d": ""}
	for _, entry := range nodes {
		record, _ := entry.(map[string]any)
		name, _ := record["name"].(string)
		version, _ := record["version"].(string)
		if version != want[name] {
			t.Fatalf("node %q version = %q, want %q", name, version, want[name])
		}
	}
}

func TestReadings__capabilitiesMatchVerificationResultsByNameAndVersion(t *testing.T) {
	cluster := newCluster(t)
	addProvider(t, cluster, providerSpec{
		Name: "provider-b",
		Capabilities: []map[string]any{
			{"name": "network.overlay", "version": "1", "scope": "cluster"},
			{"name": "storage.block", "version": "2", "scope": "node"},
		},
		Results: []map[string]any{
			{"name": "network.overlay", "version": "1", "source": "KOS", "state": "Verified"},
			{"name": "storage.block", "version": "2", "source": "KOS", "state": "Degraded", "reason": "case c-3 failed"},
		},
	})
	addProvider(t, cluster, providerSpec{
		Name:         "provider-a",
		Capabilities: []map[string]any{{"name": "compute.gpu", "version": "1"}},
		Results:      []map[string]any{{"name": "compute.gpu", "version": "1", "source": "KOS", "state": "Verified"}},
	})
	readings := &Readings{Dynamic: cluster}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, ClusterCapabilities))
	if len(rows) != 3 {
		t.Fatalf("capabilities = %d rows, want three: %v", len(rows), rows)
	}
	if rows[0]["provider"] != "provider-a" || rows[0]["capability"] != "compute.gpu" {
		t.Fatalf("first capability = %v, want provider-a/compute.gpu", rows[0])
	}
	if rows[1]["capability"] != "network.overlay" || rows[1]["state"] != "Verified" {
		t.Fatalf("second capability = %v, want network.overlay Verified", rows[1])
	}
	if rows[1]["source"] != "KOS" {
		t.Fatalf("verification source = %v, want KOS", rows[1]["source"])
	}
	if rows[2]["capability"] != "storage.block" || rows[2]["scope"] != "node" {
		t.Fatalf("third capability = %v, want storage.block on node scope", rows[2])
	}
	if rows[2]["state"] != "Degraded" || rows[2]["reason"] != "case c-3 failed" {
		t.Fatalf("verification result = %v, want the Degraded reason", rows[2])
	}
}

func TestReadings__capabilitiesLeaveUnverifiedCapabilitiesUnmarked(t *testing.T) {
	cluster := newCluster(t)
	addProvider(t, cluster, providerSpec{
		Name:         "provider",
		Capabilities: []map[string]any{{"name": "storage.block", "version": "1"}},
		Results: []map[string]any{
			{"name": "storage.block", "version": "9", "source": "KOS", "state": "Verified"},
			{"name": "another", "version": "1", "source": "KOS", "state": "Verified"},
		},
	})
	readings := &Readings{Dynamic: cluster}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, ClusterCapabilities))
	if len(rows) != 1 {
		t.Fatalf("capabilities = %v, want only the registered one", rows)
	}
	for _, field := range []string{"source", "state", "reason"} {
		if _, present := rows[0][field]; present {
			t.Fatalf("unverified capability carries %q: %v", field, rows[0])
		}
	}
}

func TestReadings__clusterHealthReportsHealthyCluster(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
	addComponent(t, cluster, "control-plane", "Running", "Healthy")
	readings := &Readings{Dynamic: cluster}

	value := objectOf(t, mustRead(t, readings, identity.Session{}, ClusterHealth))
	if value["health"] != "Healthy" {
		t.Fatalf("health = %v, want Healthy", value["health"])
	}
	reasons, _ := value["reasons"].([]any)
	if len(reasons) != 0 {
		t.Fatalf("reasons = %v, want none", reasons)
	}
}

func TestReadings__clusterHealthNamesWhatDegraded(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
	addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "4", Memory: "8Gi", Ready: false})
	addNode(t, cluster, nodeSpec{Name: "node-c", CPU: "4", Memory: "8Gi", NoReady: true})
	addComponent(t, cluster, "storage", "Running", "Degraded")
	readings := &Readings{Dynamic: cluster}

	value := objectOf(t, mustRead(t, readings, identity.Session{}, ClusterHealth))
	if value["health"] != "Degraded" {
		t.Fatalf("health = %v, want Degraded", value["health"])
	}
	reasons, _ := value["reasons"].([]any)
	joined := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		text, _ := reason.(string)
		joined = append(joined, text)
	}
	for _, want := range []string{"节点 node-b 未就绪", "节点 node-c 未就绪", "系统组件 storage 健康为 Degraded"} {
		if !slices.Contains(joined, want) {
			t.Fatalf("reasons = %v, want %q named", joined, want)
		}
	}
}

func TestReadings__clusterAllocatableSumsEveryNode(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
	addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "2", Memory: "4Gi", Ready: true})
	readings := &Readings{Dynamic: cluster}

	value := objectOf(t, mustRead(t, readings, identity.Session{}, ClusterAllocatable))
	assertQuantity(t, value, "6", "allocatable", "cpu")
	assertQuantity(t, value, "12Gi", "allocatable", "memory")
	nodes, _ := value["nodes"].([]any)
	if len(nodes) != 2 {
		t.Fatalf("node capacity = %v, want both nodes", value["nodes"])
	}
	want := map[string][2]string{"node-a": {"4", "8Gi"}, "node-b": {"2", "4Gi"}}
	for _, entry := range nodes {
		record, _ := entry.(map[string]any)
		name, _ := record["name"].(string)
		expected, known := want[name]
		if !known {
			t.Fatalf("unexpected node capacity row %v", record)
		}
		assertQuantity(t, record, expected[0], "allocatable", "cpu")
		assertQuantity(t, record, expected[1], "allocatable", "memory")
	}
}

func TestReadings__clusterUsageReportsClusterTotalAndEveryNode(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
	addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "2", Memory: "4Gi", Ready: true})
	readings := &Readings{
		Dynamic: cluster,
		Usage: &fakeUsageSource{samples: []NodeUsageSample{
			{Name: "node-b", CPU: "2", Memory: "2Gi"},
			{Name: "node-a", CPU: "1", Memory: "1Gi"},
		}},
	}

	value := objectOf(t, mustRead(t, readings, identity.Session{}, ClusterUsage))
	if value["available"] != true {
		t.Fatalf("usage available = %v, want true", value["available"])
	}
	assertQuantity(t, value, "3", "used", "cpu")
	assertQuantity(t, value, "3Gi", "used", "memory")
	nodes, _ := value["nodes"].([]any)
	if len(nodes) != 2 {
		t.Fatalf("usage nodes = %v, want both nodes", value["nodes"])
	}
	want := map[string][2]string{"node-a": {"1", "1Gi"}, "node-b": {"2", "2Gi"}}
	for _, entry := range nodes {
		record, _ := entry.(map[string]any)
		name, _ := record["name"].(string)
		expected, known := want[name]
		if !known {
			t.Fatalf("unexpected usage row %v", record)
		}
		assertQuantity(t, record, expected[0], "used", "cpu")
		assertQuantity(t, record, expected[1], "used", "memory")
	}
}

func TestReadings__clusterUsageUnavailableStates(t *testing.T) {
	cases := []struct {
		name    string
		usage   UsageSource
		reason  string
		samples []NodeUsageSample
	}{
		{
			name:   "no metric source",
			usage:  nil,
			reason: "没有接入资源指标来源",
		},
		{
			name:   "source failure",
			usage:  &fakeUsageSource{err: errors.New("metrics down")},
			reason: "读取失败",
		},
		{
			name:   "no samples",
			usage:  &fakeUsageSource{samples: nil},
			reason: "node-a, node-b",
		},
		{
			name:   "missing node sample",
			usage:  &fakeUsageSource{samples: []NodeUsageSample{{Name: "node-a", CPU: "1", Memory: "1Gi"}}},
			reason: "node-b",
		},
		{
			name:   "unparsable cpu",
			usage:  &fakeUsageSource{samples: []NodeUsageSample{{Name: "node-a", CPU: "lots", Memory: "1Gi"}, {Name: "node-b", CPU: "1", Memory: "1Gi"}}},
			reason: "无法解析",
		},
		{
			name:   "unparsable memory",
			usage:  &fakeUsageSource{samples: []NodeUsageSample{{Name: "node-a", CPU: "1", Memory: "lots"}, {Name: "node-b", CPU: "1", Memory: "1Gi"}}},
			reason: "无法解析",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			cluster := newCluster(t)
			addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
			addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "2", Memory: "4Gi", Ready: true})
			readings := &Readings{Dynamic: cluster, Usage: test.usage}

			value := mustRead(t, readings, identity.Session{}, ClusterUsage)
			assertUnavailableValue(t, value, test.reason)

			// Capacity reads from the node objects alone, so it must stay
			// readable while the metric source does not cover the cluster.
			capacity := objectOf(t, mustRead(t, readings, identity.Session{}, ClusterAllocatable))
			assertQuantity(t, capacity, "6", "allocatable", "cpu")
			assertQuantity(t, capacity, "12Gi", "allocatable", "memory")
		})
	}
}

func TestReadings__nodeUsageReportsEachNodesSample(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
	addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "2", Memory: "4Gi", Ready: true})
	readings := &Readings{
		Dynamic: cluster,
		Usage: &fakeUsageSource{samples: []NodeUsageSample{
			{Name: "node-a", CPU: "1", Memory: "1Gi"},
			{Name: "node-b", CPU: "2", Memory: "2Gi"},
		}},
	}

	value := objectOf(t, mustRead(t, readings, identity.Session{}, NodeUsage))
	if value["available"] != true {
		t.Fatalf("node usage available = %v, want true", value["available"])
	}
	nodes, _ := value["nodes"].([]any)
	if len(nodes) != 2 {
		t.Fatalf("node usage = %v, want both nodes", value["nodes"])
	}
	want := map[string][2]string{"node-a": {"1", "1Gi"}, "node-b": {"2", "2Gi"}}
	for _, entry := range nodes {
		record, _ := entry.(map[string]any)
		name, _ := record["name"].(string)
		expected, known := want[name]
		if !known {
			t.Fatalf("unexpected node usage row %v", record)
		}
		assertQuantity(t, record, expected[0], "cpu")
		assertQuantity(t, record, expected[1], "memory")
	}
}

func TestReadings__nodeUsageStatesWhyItIsUnavailable(t *testing.T) {
	cases := []struct {
		name   string
		usage  UsageSource
		reason string
	}{
		{name: "no metric source", usage: nil, reason: "没有接入资源指标来源"},
		{name: "no samples", usage: &fakeUsageSource{samples: nil}, reason: "node-a, node-b"},
		{name: "missing node sample", usage: &fakeUsageSource{samples: []NodeUsageSample{{Name: "node-a", CPU: "1", Memory: "1Gi"}}}, reason: "node-b"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			cluster := newCluster(t)
			addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
			addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "2", Memory: "4Gi", Ready: true})
			readings := &Readings{Dynamic: cluster, Usage: test.usage}

			assertUnavailableValue(t, mustRead(t, readings, identity.Session{}, NodeUsage), test.reason)

			// The node capacity item reads the node objects only, so it stays
			// readable while the metric source does not cover the nodes.
			capacity, ok := mustRead(t, readings, identity.Session{}, NodeAllocatable).([]nodeCapacity)
			if !ok {
				t.Fatalf("node allocatable value has the wrong shape")
			}
			for _, entry := range capacity {
				if entry.Name != "node-b" {
					continue
				}
				if entry.CPU != "2" || entry.Memory != "4Gi" {
					t.Fatalf("node-b capacity = %s/%s, want 2/4Gi", entry.CPU, entry.Memory)
				}
				return
			}
			t.Fatalf("node allocatable carries no node-b entry: %+v", capacity)
		})
	}
}

func TestReadings__nodeIdentityReportsNameAndLabels(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{
		Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true,
		Labels: map[string]string{"topology.kubernetes.io/zone": "east", "kubernetes.io/hostname": "node-a"},
	})
	addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "2", Memory: "4Gi", Ready: true})
	readings := &Readings{Dynamic: cluster}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, NodeIdentity))
	if got := namesOf(rows, "name"); !slices.Equal(got, []string{"node-a", "node-b"}) {
		t.Fatalf("identities = %v, want name order", got)
	}
	labels, _ := rows[0]["labels"].(map[string]any)
	if labels["topology.kubernetes.io/zone"] != "east" || labels["kubernetes.io/hostname"] != "node-a" {
		t.Fatalf("node-a labels = %v, want the node's labels", rows[0]["labels"])
	}
	if _, present := rows[1]["labels"]; present {
		t.Fatalf("node-b labels = %v, want none", rows[1]["labels"])
	}
}

func TestReadings__nodeStatusesReportReadinessAndSchedulability(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
	addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "2", Memory: "4Gi", Ready: false, Unschedulable: true})
	addNode(t, cluster, nodeSpec{Name: "node-c", CPU: "2", Memory: "4Gi", NoReady: true})
	readings := &Readings{Dynamic: cluster}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, NodeStatus))
	if got := namesOf(rows, "name"); !slices.Equal(got, []string{"node-a", "node-b", "node-c"}) {
		t.Fatalf("statuses = %v, want name order", got)
	}
	if rows[0]["ready"] != true || rows[0]["schedulable"] != true {
		t.Fatalf("node-a status = %v, want ready and schedulable", rows[0])
	}
	if rows[1]["ready"] != false || rows[1]["schedulable"] != false {
		t.Fatalf("node-b status = %v, want not ready and unschedulable", rows[1])
	}
	if rows[2]["ready"] != false {
		t.Fatalf("node-c status = %v, want a node without a Ready condition to read not ready", rows[2])
	}
}

func TestReadings__nodeConstraintsFormatTaintsAndSchedulability(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{
		Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true,
		Taints: []map[string]any{
			{"key": "dedicated", "value": "gpu", "effect": "NoSchedule"},
			{"key": "maintenance", "value": "", "effect": "NoExecute"},
		},
	})
	addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "2", Memory: "4Gi", Ready: true, Unschedulable: true})
	readings := &Readings{Dynamic: cluster}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, NodeSchedulingConstraints))
	if taints, _ := rows[0]["taints"].([]any); !slices.Equal(taints, []any{"dedicated=gpu:NoSchedule", "maintenance=:NoExecute"}) {
		t.Fatalf("node-a taints = %v, want key=value:effect", rows[0]["taints"])
	}
	if rows[0]["schedulable"] != true {
		t.Fatalf("node-a schedulable = %v, want true", rows[0]["schedulable"])
	}
	if taints, _ := rows[1]["taints"].([]any); len(taints) != 0 {
		t.Fatalf("node-b taints = %v, want none", rows[1]["taints"])
	}
	if rows[1]["schedulable"] != false {
		t.Fatalf("node-b schedulable = %v, want false", rows[1]["schedulable"])
	}
}

func TestReadings__nodeDevicesCountOccupied(t *testing.T) {
	cluster := newCluster(t)
	addDevice(t, cluster, "node-b", nil)
	addDevice(t, cluster, "node-a", []map[string]any{
		{"name": "sda", "kind": "disk", "occupancy": map[string]any{"source": "pool"}},
		{"name": "sdb", "kind": "disk"},
		{"name": "gpu0", "kind": "gpu", "occupancy": map[string]any{"source": "task"}},
	})
	readings := &Readings{Dynamic: cluster}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, NodeDevices))
	if got := namesOf(rows, "name"); !slices.Equal(got, []string{"node-a", "node-b"}) {
		t.Fatalf("devices = %v, want name order", got)
	}
	if rows[0]["devices"] != float64(3) || rows[0]["occupied"] != float64(2) {
		t.Fatalf("node-a devices = %v, want 3 devices with 2 occupied", rows[0])
	}
	if rows[1]["devices"] != float64(0) || rows[1]["occupied"] != float64(0) {
		t.Fatalf("node-b devices = %v, want an empty list", rows[1])
	}
}

func TestReadings__nodeProvidersListNodeScopedAndVolumeBoundProviders(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
	addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "2", Memory: "4Gi", Ready: true})
	addProvider(t, cluster, providerSpec{
		Name: "alpha", Health: "Healthy",
		Capabilities: []map[string]any{{"name": "storage.block", "version": "1", "scope": "node"}},
	})
	addProvider(t, cluster, providerSpec{Name: "beta", Health: "Healthy"})
	addProvider(t, cluster, providerSpec{
		Name: "cluster-only", Health: "Healthy",
		Capabilities: []map[string]any{{"name": "network.overlay", "version": "1", "scope": "cluster"}},
	})
	// node-a is bound to beta through a node-local volume, and to alpha twice:
	// an already listed node-scoped provider must not appear twice.
	addVolume(t, cluster, "default", "data", "owner", "node-local", "node-a", "beta")
	addVolume(t, cluster, "default", "cache", "owner", "node-local", "node-a", "alpha")
	addVolume(t, cluster, "default", "unbound", "owner", "node-local", "", "beta")
	addVolume(t, cluster, "default", "anonymous", "owner", "node-local", "node-a", "")
	readings := &Readings{Dynamic: cluster}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, NodeProviderStatus))
	if got := namesOf(rows, "name"); !slices.Equal(got, []string{"node-a", "node-b"}) {
		t.Fatalf("node providers = %v, want name order", got)
	}
	nodeA, _ := rows[0]["providers"].([]any)
	names := make([]string, 0, len(nodeA))
	for _, entry := range nodeA {
		provider, _ := entry.(map[string]any)
		name, _ := provider["name"].(string)
		names = append(names, name)
	}
	if !slices.Equal(names, []string{"alpha", "beta"}) {
		t.Fatalf("node-a providers = %v, want the node-scoped alpha and its bound beta once each", names)
	}
	nodeB, _ := rows[1]["providers"].([]any)
	if len(nodeB) != 1 {
		t.Fatalf("node-b providers = %v, want only the node-scoped provider", rows[1]["providers"])
	}
	provider, _ := nodeB[0].(map[string]any)
	if provider["name"] != "alpha" {
		t.Fatalf("node-b provider = %v, want alpha", provider)
	}
}

func TestReadings__nodeProvidersYieldsEmptyListWhenNoneApply(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
	addProvider(t, cluster, providerSpec{
		Name:         "cluster-only",
		Capabilities: []map[string]any{{"name": "network.overlay", "version": "1", "scope": "cluster"}},
	})
	readings := &Readings{Dynamic: cluster}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, NodeProviderStatus))
	if len(rows) != 1 {
		t.Fatalf("node providers = %v, want one node", rows)
	}
	providers, present := rows[0]["providers"]
	if !present {
		t.Fatalf("node providers = %v, want an empty list rather than a missing field", rows[0])
	}
	if list, _ := providers.([]any); len(list) != 0 {
		t.Fatalf("node providers = %v, want none", providers)
	}
}

func TestReadings__nodeMaintenanceStatesReportSchedulability(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
	addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "2", Memory: "4Gi", Ready: true, Unschedulable: true})
	readings := &Readings{Dynamic: cluster}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, NodeMaintenanceState))
	if rows[0]["name"] != "node-a" || rows[0]["schedulable"] != true {
		t.Fatalf("node-a maintenance state = %v, want schedulable", rows[0])
	}
	if rows[1]["name"] != "node-b" || rows[1]["schedulable"] != false {
		t.Fatalf("node-b maintenance state = %v, want unschedulable", rows[1])
	}
}

func TestReadings__nodeMaintenanceAffectedMapsNodeLocalVolumesToApplications(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
	addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "2", Memory: "4Gi", Ready: true})
	addVolume(t, cluster, "default", "local", "owner", "node-local", "node-a", "alpha")
	addVolume(t, cluster, "other", "local2", "owner", "node-local", "node-a", "alpha")
	addVolume(t, cluster, "default", "shared", "owner", "shared", "node-a", "alpha")
	addVolume(t, cluster, "default", "nowhere", "owner", "node-local", "", "alpha")
	addApplication(t, cluster, "team", "alpha", "owner", "default", nil, false, []string{"local", "shared"})
	addApplication(t, cluster, "default", "beta", "owner", "", nil, false, []string{"local"})
	addApplication(t, cluster, "default", "gamma", "owner", "other", nil, false, []string{"local2"})
	addApplication(t, cluster, "default", "delta", "owner", "other", nil, false, []string{"missing"})
	readings := &Readings{Dynamic: cluster}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, NodeMaintenanceAffected))
	if got := namesOf(rows, "name"); !slices.Equal(got, []string{"node-a", "node-b"}) {
		t.Fatalf("affected nodes = %v, want name order", got)
	}
	applications, _ := rows[0]["applications"].([]any)
	if !slices.Equal(applications, []any{"default/beta", "default/gamma", "team/alpha"}) {
		t.Fatalf("node-a affected applications = %v, want the sorted node-local applications", rows[0]["applications"])
	}
	empty, present := rows[1]["applications"]
	if !present {
		t.Fatalf("node-b affected applications = %v, want an empty list", rows[1])
	}
	if list, _ := empty.([]any); len(list) != 0 {
		t.Fatalf("node-b affected applications = %v, want none", empty)
	}
}

func TestReadings__maintenanceOriginsFollowTheNewestRecord(t *testing.T) {
	schedulable := corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "node-a"}}
	unschedulable := corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "node-a"},
		Spec:       corev1.NodeSpec{Unschedulable: true},
	}
	cases := []struct {
		name  string
		node  corev1.Node
		audit AuditReader
		want  string
		calls int
	}{
		{name: "schedulable node", node: schedulable, audit: &fakeAuditReader{entries: []identity.AuditEntry{{Verb: controlplane.VerbMaintain}}}, want: MaintenanceNone, calls: 0},
		{name: "no audit reader", node: unschedulable, audit: nil, want: MaintenanceUnknown, calls: 0},
		{name: "unreadable trail", node: unschedulable, audit: &fakeAuditReader{err: errors.New("audit down")}, want: MaintenanceUnknown, calls: 1},
		{name: "no maintenance record", node: unschedulable, audit: &fakeAuditReader{}, want: MaintenanceUnplanned, calls: 1},
		{name: "newest maintain", node: unschedulable, audit: &fakeAuditReader{entries: []identity.AuditEntry{{Verb: controlplane.VerbMaintain}}}, want: MaintenancePlanned, calls: 1},
		{name: "newest restore", node: unschedulable, audit: &fakeAuditReader{entries: []identity.AuditEntry{{Verb: controlplane.VerbRestore}}}, want: MaintenanceUnplanned, calls: 1},
		{name: "unexpected verb", node: unschedulable, audit: &fakeAuditReader{entries: []identity.AuditEntry{{Verb: "manual-cordon"}}}, want: MaintenanceUnplanned, calls: 1},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			readings := &Readings{Dynamic: newCluster(t), Audit: test.audit}
			if got := readings.originOf(context.Background(), test.node); got != test.want {
				t.Fatalf("origin = %q, want %q", got, test.want)
			}
			audit, ok := test.audit.(*fakeAuditReader)
			if !ok {
				return
			}
			if audit.calls != test.calls {
				t.Fatalf("audit reads = %d, want %d", audit.calls, test.calls)
			}
			if audit.calls == 0 {
				return
			}
			if audit.object != api.Group+"/Node/node-a" {
				t.Fatalf("audit object = %q, want the node's own reference", audit.object)
			}
			if !slices.Equal(audit.verbs, maintenanceVerbs) {
				t.Fatalf("audit verbs = %v, want %v", audit.verbs, maintenanceVerbs)
			}
			if !slices.Equal(audit.results, maintenanceResults) {
				t.Fatalf("audit results = %v, want %v", audit.results, maintenanceResults)
			}
			if audit.limit != 1 {
				t.Fatalf("audit limit = %d, want the newest record only", audit.limit)
			}
		})
	}
}

func TestReadings__nodeMaintenanceOriginReportsEveryNode(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true, Unschedulable: true})
	addNode(t, cluster, nodeSpec{Name: "node-b", CPU: "2", Memory: "4Gi", Ready: true})
	audit := &fakeAuditReader{entries: []identity.AuditEntry{{Verb: controlplane.VerbMaintain}}}
	readings := &Readings{Dynamic: cluster, Audit: audit}

	rows := rowsOf(t, mustRead(t, readings, identity.Session{}, NodeMaintenanceOrigin))
	if len(rows) != 2 {
		t.Fatalf("origins = %v, want both nodes", rows)
	}
	if rows[0]["name"] != "node-a" || rows[0]["origin"] != MaintenancePlanned {
		t.Fatalf("node-a origin = %v, want planned", rows[0])
	}
	if rows[1]["name"] != "node-b" || rows[1]["origin"] != MaintenanceNone {
		t.Fatalf("node-b origin = %v, want none", rows[1])
	}
}

func TestReadings__nodeLevelConfigurationStatesItsReason(t *testing.T) {
	readings := &Readings{}
	assertUnavailableValue(t, mustRead(t, readings, identity.Session{}, NodeLevelConfiguration), NodeConfigurationReason)
}

func TestReadings__settingValueReadsTheDeclaredItemOrEmpty(t *testing.T) {
	cases := []struct {
		name    string
		reader  SettingReader
		want    string
		wantErr string
	}{
		{
			name:    "no settings domain",
			reader:  nil,
			wantErr: controlplane.CodeInternal,
		},
		{
			name:    "settings domain failure",
			reader:  &fakeSettingReader{failure: &controlplane.Error{Code: controlplane.CodeDatabaseUnavailable, Message: "database down"}},
			wantErr: controlplane.CodeDatabaseUnavailable,
		},
		{
			name: "value written",
			reader: &fakeSettingReader{items: []settings.Item{
				{ID: "another", Value: "ignored"},
				{ID: ClusterMaintenanceWindow, Value: "Sun 02:00-04:00"},
			}},
			want: "Sun 02:00-04:00",
		},
		{
			name:   "item never written",
			reader: &fakeSettingReader{items: []settings.Item{{ID: "another", Value: "ignored"}}},
			want:   "",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			readings := &Readings{Settings: test.reader}
			reading, failure := readings.Read(context.Background(), identity.Session{}, extension.PageItem{ID: ClusterMaintenanceWindow})
			if test.wantErr != "" {
				if failure == nil {
					t.Fatalf("read succeeded with %v, want %s", reading.Value, test.wantErr)
				}
				if failure.Code != test.wantErr {
					t.Fatalf("failure code = %q, want %q (%s)", failure.Code, test.wantErr, failure.Message)
				}
				return
			}
			if failure != nil {
				t.Fatalf("read item: %s (%s)", failure.Message, failure.Code)
			}
			if value, _ := reading.Value.(string); value != test.want {
				t.Fatalf("setting value = %v, want %q", reading.Value, test.want)
			}
		})
	}
}

func TestReadings__unknownItemIsUnreadable(t *testing.T) {
	readings := &Readings{}
	reading, failure := readings.Read(context.Background(), identity.Session{}, extension.PageItem{ID: "not-a-declared-item"})
	if failure == nil {
		t.Fatalf("unknown item read succeeded with %v", reading.Value)
	}
	if failure.Code != controlplane.CodeInternal || failure.Stage != controlplane.StageRead {
		t.Fatalf("failure = %+v, want an internal read failure", failure)
	}
	if !strings.Contains(failure.Message, "not-a-declared-item") {
		t.Fatalf("message = %q, want it to name the item", failure.Message)
	}
}

func TestReadings__unknownKernelKindIsUnreadable(t *testing.T) {
	readings := &Readings{Dynamic: newCluster(t)}
	objects, failure := readings.kernel(context.Background(), "NotAKernelKind")
	if failure == nil {
		t.Fatalf("unknown kernel kind read returned %v", objects)
	}
	if failure.Code != controlplane.CodeInternal {
		t.Fatalf("failure code = %q, want %q", failure.Code, controlplane.CodeInternal)
	}
}

func TestReadings__nilClientReportsClusterUnavailable(t *testing.T) {
	readings := &Readings{}
	reading, failure := readings.Read(context.Background(), identity.Session{}, extension.PageItem{ID: ClusterNodesAndRoles})
	if failure == nil {
		t.Fatalf("nil client read succeeded with %v", reading.Value)
	}
	if failure.Code != controlplane.CodeClusterUnavailable || !failure.Retryable {
		t.Fatalf("failure = %+v, want a retryable cluster-unavailable failure", failure)
	}
}

func TestReadings__listFailureReportsClusterUnavailable(t *testing.T) {
	cluster := newCluster(t)
	cluster.PrependReactor("list", "nodes", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("api server down")
	})
	readings := &Readings{Dynamic: cluster}

	reading, failure := readings.Read(context.Background(), identity.Session{}, extension.PageItem{ID: ClusterNodesAndRoles})
	if failure == nil {
		t.Fatalf("failing list read succeeded with %v", reading.Value)
	}
	if failure.Code != controlplane.CodeClusterUnavailable || !failure.Retryable {
		t.Fatalf("failure = %+v, want a retryable cluster-unavailable failure", failure)
	}
}

func TestReadings__malformedObjectReportsInternal(t *testing.T) {
	cluster := newCluster(t)
	addObject(t, cluster, schema.GroupVersionResource{Version: "v1", Resource: "nodes"}, "", map[string]any{
		"apiVersion": "v1",
		"kind":       "Node",
		"metadata":   map[string]any{"name": "node-a"},
		"status":     map[string]any{"allocatable": "not-an-object"},
	})
	readings := &Readings{Dynamic: cluster}

	reading, failure := readings.Read(context.Background(), identity.Session{}, extension.PageItem{ID: ClusterNodesAndRoles})
	if failure == nil {
		t.Fatalf("malformed object read succeeded with %v", reading.Value)
	}
	if failure.Code != controlplane.CodeInternal || !strings.Contains(failure.Message, "node-a") {
		t.Fatalf("failure = %+v, want an internal failure naming the object", failure)
	}
}

func TestReadings__everyDeclaredItemResolvesFromAFullyPopulatedCluster(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{
		Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true,
		Labels: map[string]string{"node-role.kubernetes.io/worker": ""},
	})
	addComponent(t, cluster, "control-plane", "Running", "Healthy")
	addProvider(t, cluster, providerSpec{
		Name: "standard", Health: "Healthy",
		Capabilities: []map[string]any{{"name": "storage.block", "version": "1"}},
		Results:      []map[string]any{{"name": "storage.block", "version": "1", "source": "KOS", "state": "Verified"}},
	})
	addDevice(t, cluster, "node-a", []map[string]any{{"name": "sda"}})
	addVolume(t, cluster, "default", "data", "owner", "node-local", "node-a", "standard")
	addApplication(t, cluster, "default", "shop", "owner", "", nil, false, []string{"data"})
	readings := &Readings{
		Dynamic:  cluster,
		Settings: &fakeSettingReader{items: []settings.Item{{ID: ClusterMaintenanceWindow, Value: "Sun 02:00-04:00"}}},
		Audit:    &fakeAuditReader{},
		Usage:    &fakeUsageSource{samples: []NodeUsageSample{{Name: "node-a", CPU: "1", Memory: "1Gi"}}},
		Members:  &fakeMemberSource{accounts: []identity.Account{{Username: "owner", Role: write.RoleOwner}}},
	}

	for _, page := range Declaration().Contributions.Pages {
		for _, item := range page.Items {
			reading, failure := readings.Read(context.Background(), identity.Session{Username: "owner", Role: write.RoleOwner}, item)
			if failure != nil {
				t.Fatalf("item %q of page %q: %s (%s)", item.ID, page.ID, failure.Message, failure.Code)
			}
			if reading.Value == nil {
				t.Fatalf("item %q of page %q carries no value", item.ID, page.ID)
			}
			if reading.ObservedAt.IsZero() {
				t.Fatalf("item %q of page %q carries no observation time", item.ID, page.ID)
			}
		}
	}
}

func TestReadings__readStampsObservedAtFromTheClock(t *testing.T) {
	fixed := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	readings := &Readings{Now: func() time.Time { return fixed }}
	reading, failure := readings.Read(context.Background(), identity.Session{}, extension.PageItem{ID: NodeLevelConfiguration})
	if failure != nil {
		t.Fatalf("read item: %s (%s)", failure.Message, failure.Code)
	}
	if !reading.ObservedAt.Equal(fixed) {
		t.Fatalf("observed at %s, want %s", reading.ObservedAt, fixed)
	}

	readings = &Readings{}
	reading, failure = readings.Read(context.Background(), identity.Session{}, extension.PageItem{ID: NodeLevelConfiguration})
	if failure != nil {
		t.Fatalf("read item: %s (%s)", failure.Message, failure.Code)
	}
	if reading.ObservedAt.IsZero() || time.Since(reading.ObservedAt) > time.Minute {
		t.Fatalf("observed at %s, want the current time", reading.ObservedAt)
	}
}

// TestReadings__windowStaysWhileNodeChangesAndRecoversAfterOutage checks the
// two settings sources do not move each other (SETTINGS-C-36, SETTINGS-C-72,
// SETTINGS-C-138): cordoning a node changes the node-status item while the
// window value stays, and a database outage states its reason before the same
// stored value reads again.
func TestReadings__windowStaysWhileNodeChangesAndRecoversAfterOutage(t *testing.T) {
	cluster := newCluster(t)
	addNode(t, cluster, nodeSpec{Name: "node-a", CPU: "4", Memory: "8Gi", Ready: true})
	settingsReader := &fakeSettingReader{items: []settings.Item{
		{ID: ClusterMaintenanceWindow, Value: "Sun 02:00-04:00"},
	}}
	readings := &Readings{Dynamic: cluster, Settings: settingsReader}

	windowBefore := mustRead(t, readings, ownerSession, ClusterMaintenanceWindow)
	if windowBefore != "Sun 02:00-04:00" {
		t.Fatalf("window = %v, want the stored value", windowBefore)
	}
	statusBefore := rowsOf(t, mustRead(t, readings, ownerSession, NodeStatus))
	if statusBefore[0]["schedulable"] != true {
		t.Fatalf("node status = %v, want a schedulable node", statusBefore)
	}

	cordonNode(t, cluster, "node-a")

	statusAfter := rowsOf(t, mustRead(t, readings, ownerSession, NodeStatus))
	if statusAfter[0]["schedulable"] != false {
		t.Fatalf("node status after the cordon = %v, want the object's new value", statusAfter)
	}
	if windowAfter := mustRead(t, readings, ownerSession, ClusterMaintenanceWindow); windowAfter != windowBefore {
		t.Fatalf("window after the node change = %v, want the unchanged %v", windowAfter, windowBefore)
	}

	settingsReader.failure = &controlplane.Error{
		Code:    controlplane.CodeDatabaseUnavailable,
		Message: "控制面数据库不可用",
	}
	if _, failure := readings.Read(context.Background(), ownerSession, extension.PageItem{ID: ClusterMaintenanceWindow}); failure == nil {
		t.Fatal("the window read succeeded while the database was down")
	} else if failure.Code != controlplane.CodeDatabaseUnavailable || failure.Message == "" {
		t.Fatalf("outage failure = %s/%q, want the database reason", failure.Code, failure.Message)
	}

	settingsReader.failure = nil
	if recovered := mustRead(t, readings, ownerSession, ClusterMaintenanceWindow); recovered != windowBefore {
		t.Fatalf("window after recovery = %v, want the retained %v", recovered, windowBefore)
	}
}
