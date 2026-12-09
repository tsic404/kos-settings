package kossettings

import (
	"net/http"
	"testing"

	"github.com/tsic404/kosd/pkg/extension"
	"github.com/tsic404/kosd/pkg/write"
)

// settingsPageOrder is the item order SETTINGS-C-36 fixes for the settings
// page; the cluster group comes first, then the node group.
var settingsPageOrder = []struct {
	id     string
	source string
}{
	{ClusterNodesAndRoles, extension.PageSourceObject},
	{ClusterSystemComponents, extension.PageSourceObject},
	{ClusterNetworkAndStorage, extension.PageSourceObject},
	{ClusterVersion, extension.PageSourceComputed},
	{ClusterCapabilities, extension.PageSourceObject},
	{ClusterHealth, extension.PageSourceComputed},
	{ClusterMaintenanceWindow, extension.PageSourceDatabase},
	{ClusterAllocatable, extension.PageSourceObject},
	{ClusterUsage, extension.PageSourceMetric},
	{NodeIdentity, extension.PageSourceObject},
	{NodeStatus, extension.PageSourceObject},
	{NodeSchedulingConstraints, extension.PageSourceObject},
	{NodeDevices, extension.PageSourceObject},
	{NodeProviderStatus, extension.PageSourceObject},
	{NodeAllocatable, extension.PageSourceObject},
	{NodeUsage, extension.PageSourceMetric},
	{NodeMaintenanceState, extension.PageSourceObject},
	{NodeMaintenanceAffected, extension.PageSourceComputed},
	{NodeMaintenanceOrigin, extension.PageSourceDatabase},
	{NodeLevelConfiguration, extension.PageSourceRead},
}

func TestDeclaration__contributesOneClusterSettingAndTwoPages(t *testing.T) {
	declaration := Declaration()
	if declaration.Identifier != Identifier {
		t.Fatalf("identifier = %q, want %q", declaration.Identifier, Identifier)
	}
	if declaration.Version != Version {
		t.Fatalf("version = %q, want %q", declaration.Version, Version)
	}
	if declaration.FrameworkVersion != FrameworkVersion {
		t.Fatalf("framework version = %q, want %q", declaration.FrameworkVersion, FrameworkVersion)
	}

	settings := declaration.Contributions.Settings
	if len(settings) != 1 {
		t.Fatalf("declares %d settings, want the one cluster policy: %+v", len(settings), settings)
	}
	window := settings[0]
	if window.ID != ClusterMaintenanceWindow {
		t.Fatalf("setting id = %q, want %q", window.ID, ClusterMaintenanceWindow)
	}
	if window.Scope != extension.SettingScopeCluster {
		t.Fatalf("setting scope = %q, want Cluster", window.Scope)
	}
	if window.Writer != extension.SettingWriterUser {
		t.Fatalf("setting writer = %q, want User", window.Writer)
	}
	if !window.Editable {
		t.Fatal("the maintenance window is not editable by the user")
	}

	pages := declaration.Contributions.Pages
	if len(pages) != 2 {
		t.Fatalf("declares %d pages, want the settings and users pages: %+v", len(pages), pages)
	}
	if pages[0].ID != PageSettings {
		t.Fatalf("first page = %q, want %q", pages[0].ID, PageSettings)
	}
	if pages[1].ID != PageUsers {
		t.Fatalf("second page = %q, want %q", pages[1].ID, PageUsers)
	}
}

func TestDeclaration__settingsPageDeclaresItemsInFrozenOrder(t *testing.T) {
	page := settingsPage()
	if page.ID != PageSettings || page.Title != "系统设置" || page.Location != "panel" {
		t.Fatalf("page identity = %q/%q/%q, want the settings page in the panel", page.ID, page.Title, page.Location)
	}
	if len(page.Items) != len(settingsPageOrder) {
		t.Fatalf("settings page declares %d items, want %d: %+v", len(page.Items), len(settingsPageOrder), page.Items)
	}
	for index, expected := range settingsPageOrder {
		item := page.Items[index]
		if item.ID != expected.id {
			t.Fatalf("item %d = %q, want %q", index, item.ID, expected.id)
		}
		if item.Source != expected.source {
			t.Fatalf("item %q source = %q, want %q", item.ID, item.Source, expected.source)
		}
		if item.Reference != reference(expected.id) {
			t.Fatalf("item %q reference = %q, want %q", item.ID, item.Reference, reference(expected.id))
		}
		switch expected.id {
		case ClusterMaintenanceWindow:
			if item.Action != ActionSetMaintenanceWindow {
				t.Fatalf("policy item action = %q, want %q", item.Action, ActionSetMaintenanceWindow)
			}
			if item.Reason != "" {
				t.Fatalf("policy item carries the fact reason %q", item.Reason)
			}
		case NodeLevelConfiguration:
			if item.Action != "" {
				t.Fatalf("node-level configuration offers the action %q", item.Action)
			}
			if item.Reason != NodeConfigurationReason {
				t.Fatalf("node-level configuration reason = %q, want %q", item.Reason, NodeConfigurationReason)
			}
		default:
			if item.Action != "" {
				t.Fatalf("fact item %q offers the action %q", item.ID, item.Action)
			}
			if item.Reason != ObservedReason {
				t.Fatalf("fact item %q reason = %q, want %q", item.ID, item.Reason, ObservedReason)
			}
		}
		if item.Label == "" {
			t.Fatalf("item %q carries no label", item.ID)
		}
	}
}

func TestDeclaration__settingsPageActionsAreTheOwnersWrites(t *testing.T) {
	page := settingsPage()
	if len(page.Actions) != 3 {
		t.Fatalf("settings page declares %d actions, want three: %+v", len(page.Actions), page.Actions)
	}
	expected := map[string]extension.Action{
		ActionSetMaintenanceWindow: {
			ID: ActionSetMaintenanceWindow, Method: http.MethodPut,
			Path: "/api/v1/settings/" + ClusterMaintenanceWindow, RequiredRole: string(write.RoleOwner),
		},
		ActionStartMaintenance: {
			ID: ActionStartMaintenance, Method: http.MethodPost,
			Path: "/api/v1/node-maintenance?node={node}&downtime={downtime}", RequiredRole: string(write.RoleOwner),
		},
		ActionRestoreMaintenance: {
			ID: ActionRestoreMaintenance, Method: http.MethodDelete,
			Path: "/api/v1/node-maintenance/{node}", RequiredRole: string(write.RoleOwner),
		},
	}
	for _, action := range page.Actions {
		want, declared := expected[action.ID]
		if !declared {
			t.Fatalf("undeclared action %q: %+v", action.ID, page.Actions)
		}
		if action != want {
			t.Fatalf("action %q = %+v, want %+v", action.ID, action, want)
		}
	}
}

func TestDeclaration__usersPageDeclaresThreeItemsAndTheirActions(t *testing.T) {
	page := usersPage()
	if page.ID != PageUsers || page.Title != "用户" || page.Location != "panel" {
		t.Fatalf("page identity = %q/%q/%q, want the users page in the panel", page.ID, page.Title, page.Location)
	}
	items := map[string]extension.PageItem{}
	for _, item := range page.Items {
		items[item.ID] = item
	}
	if len(page.Items) != 3 || len(items) != 3 {
		t.Fatalf("users page declares %d items, want three: %+v", len(page.Items), page.Items)
	}
	for id, source := range map[string]string{
		UserMembersAndRoles:    extension.PageSourceDatabase,
		UserAppVisibility:      extension.PageSourceObject,
		UserAppAndVolumeOwners: extension.PageSourceObject,
	} {
		item, declared := items[id]
		if !declared {
			t.Fatalf("users page lacks item %q: %+v", id, page.Items)
		}
		if item.Source != source {
			t.Fatalf("item %q source = %q, want %q", id, item.Source, source)
		}
		if item.Reference != reference(id) {
			t.Fatalf("item %q reference = %q, want %q", id, item.Reference, reference(id))
		}
		if item.Reason != "" {
			t.Fatalf("item %q carries the fact reason %q", id, item.Reason)
		}
	}
	if items[UserMembersAndRoles].Action != ActionSetMemberRole {
		t.Fatalf("member item action = %q, want %q", items[UserMembersAndRoles].Action, ActionSetMemberRole)
	}
	if items[UserAppVisibility].Action != ActionSetAppVisibility {
		t.Fatalf("visibility item action = %q, want %q", items[UserAppVisibility].Action, ActionSetAppVisibility)
	}
	if items[UserAppAndVolumeOwners].Action != ActionTransferOwner {
		t.Fatalf("ownership item action = %q, want %q", items[UserAppAndVolumeOwners].Action, ActionTransferOwner)
	}

	if len(page.Actions) != 3 {
		t.Fatalf("users page declares %d actions, want three: %+v", len(page.Actions), page.Actions)
	}
	actions := map[string]extension.Action{}
	for _, action := range page.Actions {
		actions[action.ID] = action
	}
	member := actions[ActionSetMemberRole]
	if member.Method != http.MethodPut || member.Path != "/api/v1/accounts/{username}" || member.RequiredRole != string(write.RoleOwner) {
		t.Fatalf("member role action = %+v, want an Owner PUT on the account", member)
	}
	visibility := actions[ActionSetAppVisibility]
	if visibility.Method != http.MethodPut ||
		visibility.Path != "/api/v1/resources/Application/{name}?namespace={namespace}" ||
		visibility.RequiredRole != "" {
		t.Fatalf("visibility action = %+v, want an every-role PUT on the application", visibility)
	}
	transfer := actions[ActionTransferOwner]
	if transfer.Method != http.MethodPut ||
		transfer.Path != "/api/v1/resources/{kind}/{name}?namespace={namespace}" ||
		transfer.RequiredRole != string(write.RoleOwner) {
		t.Fatalf("transfer action = %+v, want an Owner PUT on the owned object", transfer)
	}
}

func TestDeclaration__nodeLevelConfigurationExplainsWhyItIsUnread(t *testing.T) {
	if NodeConfigurationReason == "" || NodeConfigurationReason == ObservedReason {
		t.Fatalf("node-level configuration reason = %q, want its own explanation", NodeConfigurationReason)
	}
	value := unavailableValue(NodeConfigurationReason)
	if value["available"] != false {
		t.Fatalf("unavailable value = %+v, want available=false", value)
	}
	if value["reason"] != NodeConfigurationReason {
		t.Fatalf("unavailable reason = %v, want %q", value["reason"], NodeConfigurationReason)
	}
}
