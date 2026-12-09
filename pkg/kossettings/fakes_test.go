package kossettings

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/tsic404/kosd/api"
	"github.com/tsic404/kosd/api/v1beta1"
	"github.com/tsic404/kosd/pkg/controlplane"
	"github.com/tsic404/kosd/pkg/identity"
	"github.com/tsic404/kosd/pkg/settings"
)

// fakeUsageSource is a controllable UsageSource.
type fakeUsageSource struct {
	samples []NodeUsageSample
	err     error
}

func (f *fakeUsageSource) NodeUsage(context.Context) ([]NodeUsageSample, error) {
	return f.samples, f.err
}

// fakeSettingReader is a controllable SettingReader; it records the arguments
// of the last read.
type fakeSettingReader struct {
	items     []settings.Item
	failure   *controlplane.Error
	session   identity.Session
	node      string
	callCount int
}

func (f *fakeSettingReader) Items(_ context.Context, session identity.Session, node string) ([]settings.Item, *controlplane.Error) {
	f.session, f.node = session, node
	f.callCount++
	return f.items, f.failure
}

// fakeAuditReader is a controllable AuditReader; it records the scope of the
// last read.
type fakeAuditReader struct {
	entries []identity.AuditEntry
	err     error

	object  string
	verbs   []string
	results []string
	limit   int
	calls   int
}

func (f *fakeAuditReader) RecentAuditEntriesForObject(_ context.Context, object string, verbs, results []string, limit int) ([]identity.AuditEntry, error) {
	f.object, f.verbs, f.results, f.limit = object, verbs, results, limit
	f.calls++
	return f.entries, f.err
}

// fakeMemberSource is a controllable MemberSource.
type fakeMemberSource struct {
	accounts []identity.Account
	err      error
}

func (f *fakeMemberSource) ListAccounts(context.Context) ([]identity.Account, error) {
	return f.accounts, f.err
}

// newCluster builds a fake dynamic client holding the kernel objects and the
// native nodes the readings consume. The scheme stores unstructured objects so
// the tests shape exactly the JSON the decoder sees.
func newCluster(t *testing.T) *dynamicfake.FakeDynamicClient {
	t.Helper()
	scheme := runtime.NewScheme()
	lists := map[schema.GroupVersionResource]string{}
	add := func(gvk schema.GroupVersionKind, resource string) {
		scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
		scheme.AddKnownTypeWithName(gvk.GroupVersion().WithKind(gvk.Kind+"List"), &unstructured.UnstructuredList{})
		lists[gvk.GroupVersion().WithResource(resource)] = gvk.Kind + "List"
	}
	add(schema.GroupVersionKind{Version: "v1", Kind: "Node"}, "nodes")
	for _, kind := range []string{"Application", "Provider", "SystemComponent", "NodeDevice", "Volume"} {
		resource, ok := api.ResourceName(kind)
		if !ok {
			t.Fatalf("kernel kind %q has no resource name", kind)
		}
		add(schema.GroupVersionKind{Group: api.Group, Version: v1beta1.GroupVersion.Version, Kind: kind}, resource)
	}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, lists)
}

// addObject stores one object under an explicit resource.
func addObject(t *testing.T, cluster dynamic.Interface, gvr schema.GroupVersionResource, namespace string, object map[string]any) {
	t.Helper()
	var err error
	_, err = cluster.Resource(gvr).Namespace(namespace).Create(context.Background(), &unstructured.Unstructured{Object: object}, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("create %s %q: %v", gvr.Resource, object["metadata"], err)
	}
}

// kernelGVR resolves one kernel kind to its fake resource.
func kernelGVR(t *testing.T, kind string) schema.GroupVersionResource {
	t.Helper()
	resource, ok := api.ResourceName(kind)
	if !ok {
		t.Fatalf("kernel kind %q has no resource name", kind)
	}
	return schema.GroupVersionResource{Group: api.Group, Version: v1beta1.GroupVersion.Version, Resource: resource}
}

// nodeSpec is the shape of one node a test writes.
type nodeSpec struct {
	Name          string
	CPU           string
	Memory        string
	Version       string
	NoVersion     bool
	Ready         bool
	NoReady       bool
	Unschedulable bool
	Labels        map[string]string
	Taints        []map[string]any
}

// addNode writes one node.
func addNode(t *testing.T, cluster dynamic.Interface, spec nodeSpec) {
	t.Helper()
	conditions := []any{}
	if !spec.NoReady {
		status := "False"
		if spec.Ready {
			status = "True"
		}
		conditions = append(conditions, map[string]any{"type": "Ready", "status": status})
	}
	labels := map[string]any{}
	for key, value := range spec.Labels {
		labels[key] = value
	}
	version := spec.Version
	if version == "" && !spec.NoVersion {
		version = "v1.37.0"
	}
	taints := make([]any, 0, len(spec.Taints))
	for _, taint := range spec.Taints {
		taints = append(taints, taint)
	}
	object := map[string]any{
		"apiVersion": "v1",
		"kind":       "Node",
		"metadata":   map[string]any{"name": spec.Name, "labels": labels},
		"spec":       map[string]any{"unschedulable": spec.Unschedulable, "taints": taints},
		"status": map[string]any{
			"conditions":  conditions,
			"allocatable": map[string]any{"cpu": spec.CPU, "memory": spec.Memory},
			"nodeInfo":    map[string]any{"kubeletVersion": version},
		},
	}
	addObject(t, cluster, schema.GroupVersionResource{Version: "v1", Resource: "nodes"}, "", object)
}

// addComponent writes one SystemComponent.
func addComponent(t *testing.T, cluster dynamic.Interface, name, phase, health string) {
	t.Helper()
	object := map[string]any{
		"apiVersion": api.Group + "/" + v1beta1.GroupVersion.Version,
		"kind":       "SystemComponent",
		"metadata":   map[string]any{"name": name},
		"status":     map[string]any{"phase": phase, "health": map[string]any{"state": health}},
	}
	addObject(t, cluster, kernelGVR(t, "SystemComponent"), "", object)
}

// providerSpec is the shape of one Provider a test writes.
type providerSpec struct {
	Name           string
	Version        string
	Health         string
	StorageClasses []string
	Capabilities   []map[string]any
	Results        []map[string]any
}

// addProvider writes one Provider with its registered capabilities and the
// verification results its status carries.
func addProvider(t *testing.T, cluster dynamic.Interface, spec providerSpec) {
	t.Helper()
	capabilities := make([]any, 0, len(spec.Capabilities))
	for _, capability := range spec.Capabilities {
		capabilities = append(capabilities, capability)
	}
	results := make([]any, 0, len(spec.Results))
	for _, result := range spec.Results {
		results = append(results, result)
	}
	classes := make([]any, 0, len(spec.StorageClasses))
	for _, class := range spec.StorageClasses {
		classes = append(classes, class)
	}
	object := map[string]any{
		"apiVersion": api.Group + "/" + v1beta1.GroupVersion.Version,
		"kind":       "Provider",
		"metadata":   map[string]any{"name": spec.Name},
		"spec": map[string]any{
			"version":        spec.Version,
			"storageClasses": classes,
			"capabilities":   capabilities,
		},
		"status": map[string]any{
			"health":       map[string]any{"state": spec.Health},
			"capabilities": results,
		},
	}
	addObject(t, cluster, kernelGVR(t, "Provider"), "", object)
}

// addDevice writes one NodeDevice with the listed device facts.
func addDevice(t *testing.T, cluster dynamic.Interface, name string, devices []map[string]any) {
	t.Helper()
	facts := make([]any, 0, len(devices))
	for _, device := range devices {
		facts = append(facts, device)
	}
	object := map[string]any{
		"apiVersion": api.Group + "/" + v1beta1.GroupVersion.Version,
		"kind":       "NodeDevice",
		"metadata":   map[string]any{"name": name},
		"spec":       map[string]any{"node": name, "devices": facts},
	}
	addObject(t, cluster, kernelGVR(t, "NodeDevice"), "", object)
}

// addVolume writes one Volume with its owner, mobility and resolved node.
func addVolume(t *testing.T, cluster dynamic.Interface, namespace, name, owner, mobility, node, provider string) {
	t.Helper()
	status := map[string]any{}
	if node != "" {
		status["node"] = node
	}
	if provider != "" {
		status["provider"] = map[string]any{"name": provider}
	}
	object := map[string]any{
		"apiVersion": api.Group + "/" + v1beta1.GroupVersion.Version,
		"kind":       "Volume",
		"metadata":   map[string]any{"name": name, "namespace": namespace},
		"spec":       map[string]any{"owner": owner, "mobility": mobility, "capacity": "1Gi"},
		"status":     status,
	}
	addObject(t, cluster, kernelGVR(t, "Volume"), namespace, object)
}

// addApplication writes one Application with the visibility, declared
// namespace and referenced volumes the user page reads.
func addApplication(t *testing.T, cluster dynamic.Interface, namespace, name, owner, specNamespace string, members []string, allowGuests bool, volumes []string) {
	t.Helper()
	listed := make([]any, 0, len(members))
	for _, member := range members {
		listed = append(listed, member)
	}
	referenced := make([]any, 0, len(volumes))
	for _, volume := range volumes {
		referenced = append(referenced, volume)
	}
	spec := map[string]any{
		"owner":      owner,
		"visibility": map[string]any{"members": listed, "allowGuests": allowGuests},
		"volumes":    referenced,
	}
	if specNamespace != "" {
		spec["namespace"] = specNamespace
	}
	object := map[string]any{
		"apiVersion": api.Group + "/" + v1beta1.GroupVersion.Version,
		"kind":       "Application",
		"metadata":   map[string]any{"name": name, "namespace": namespace},
		"spec":       spec,
	}
	addObject(t, cluster, kernelGVR(t, "Application"), namespace, object)
}

// updateApplicationSpec rewrites one application's spec in place, the way a
// visibility write or an owner transfer does.
func updateApplicationSpec(t *testing.T, cluster dynamic.Interface, namespace, name string, mutate func(spec map[string]any)) {
	t.Helper()
	gvr := kernelGVR(t, "Application")
	object, err := cluster.Resource(gvr).Namespace(namespace).Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("read application %s/%s: %v", namespace, name, err)
	}
	spec, _ := object.Object["spec"].(map[string]any)
	if spec == nil {
		t.Fatalf("application %s/%s carries no spec", namespace, name)
	}
	mutate(spec)
	object.Object["spec"] = spec
	if _, err := cluster.Resource(gvr).Namespace(namespace).Update(context.Background(), object, metav1.UpdateOptions{}); err != nil {
		t.Fatalf("update application %s/%s: %v", namespace, name, err)
	}
}

// cordonNode rewrites one node's unschedulable field, the way a maintenance
// start or a manual cordon does.
func cordonNode(t *testing.T, cluster dynamic.Interface, name string) {
	t.Helper()
	resource := schema.GroupVersionResource{Version: "v1", Resource: "nodes"}
	object, err := cluster.Resource(resource).Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("read node %q: %v", name, err)
	}
	object.Object["spec"] = map[string]any{"unschedulable": true}
	if _, err := cluster.Resource(resource).Update(context.Background(), object, metav1.UpdateOptions{}); err != nil {
		t.Fatalf("cordon node %q: %v", name, err)
	}
}
