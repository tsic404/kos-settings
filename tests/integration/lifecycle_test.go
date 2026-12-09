package integration

import (
	"strings"
	"testing"
	"time"

	"github.com/tsic404/kosd/pkg/extension"

	"github.com/tsic404/kos-settings/pkg/kossettings"
	"github.com/tsic404/kos-settings/tests/integration/fixtures"
)

// TestPackageLifecycle__UninstallWithdrawsOnlySettingsContributions checks the
// install gate over the real artifact: with both products installed the
// projection serves the settings and users pages and the maintenance-window
// setting; evaluating again without kos-settings withdraws exactly those and
// leaves the other product's page and setting and the kernel's object classes
// and capabilities untouched (KOSD-C-17, KOSD-C-28, KOSD-C-29).
func TestPackageLifecycle__UninstallWithdrawsOnlySettingsContributions(t *testing.T) {
	created := time.Unix(1, 0)
	settingsRequest := settingsPackage(t, created)
	other := fixtures.OtherProduct(t, created.Add(time.Second))

	bothRequests := []extension.Request{settingsRequest, other}
	if result := component(t, bothRequests, componentName); result.Phase != extension.PhaseReady {
		t.Fatalf("settings component = %s/%s, want ready", result.Phase, result.Reason)
	}
	both := install(t, bothRequests...)
	pages := pageIDs(both)
	for _, id := range []string{kossettings.PageSettings, kossettings.PageUsers} {
		if !pages[id] {
			t.Fatalf("pages = %v, want %q while installed", pages, id)
		}
	}
	if !settingIDs(both)[kossettings.ClusterMaintenanceWindow] {
		t.Fatalf("settings = %v, want the maintenance window while installed", both.Settings())
	}

	after := install(t, other)
	remaining := pageIDs(after)
	for _, id := range []string{kossettings.PageSettings, kossettings.PageUsers} {
		if remaining[id] {
			t.Fatalf("pages = %v, want %q withdrawn with its component", remaining, id)
		}
	}
	if remaining["other-page"] == false {
		t.Fatalf("pages after the uninstall = %v, want the other product's page intact", remaining)
	}
	if settingIDs(after)[kossettings.ClusterMaintenanceWindow] {
		t.Fatalf("settings after the uninstall = %v, want the maintenance window withdrawn", after.Settings())
	}
	if !settingIDs(after)["other-setting"] {
		t.Fatalf("settings after the uninstall = %v, want the other product's setting intact", after.Settings())
	}
	if len(after.ObjectClasses()) != 0 || len(both.ObjectClasses()) != 0 {
		t.Fatalf("object classes after the uninstall = %v, want none from a page-only product", after.ObjectClasses())
	}
	beforeCapabilities := len(both.Capabilities())
	if got := len(after.Capabilities()); got != beforeCapabilities {
		t.Fatalf("kernel capabilities after the uninstall = %d, want the %d before it", got, beforeCapabilities)
	}
}

// TestPackageLifecycle__ReinstallRestoresPagesAndReadsTheStoredWindow checks
// that reinstalling the same artifact brings the two pages and the setting
// back and the window the owner wrote before the withdrawal is still readable.
//
// It deliberately does not claim KOSD-C-29's retention rule: this fixture
// keeps the value store across the evaluation, the kernel's uninstall handler
// is not exercised here. The manifest's declared retention (pages keep=false,
// settings keep=true) is asserted by the unit tests instead.
func TestPackageLifecycle__ReinstallRestoresPagesAndReadsTheStoredWindow(t *testing.T) {
	created := time.Unix(1, 0)
	settingsRequest := settingsPackage(t, created)
	cluster := fixtures.ObjectSet(t)
	values := fixtures.NewValues()

	first := fixtures.NewShell(t, install(t, settingsRequest), cluster, values)
	if _, failure := first.Settings.Set(t.Context(), fixtures.Owner, kossettings.ClusterMaintenanceWindow, "", windowValue); failure != nil {
		t.Fatalf("write the maintenance window: %s (%s)", failure.Message, failure.Code)
	}
	written := fixtures.ItemsByID(t, fixtures.ReadPage(t, first, fixtures.Owner, kossettings.PageSettings))
	if got := fixtures.String(written[kossettings.ClusterMaintenanceWindow], "value"); got != windowValue {
		t.Fatalf("window before the withdrawal = %q, want %q", got, windowValue)
	}

	// Withdraw, then reinstall the same artifact bytes and digest.
	if ids := pageIDs(install(t)); ids[kossettings.PageSettings] {
		t.Fatalf("pages while withdrawn = %v, want the settings page gone", ids)
	}
	reinstalled := fixtures.NewShell(t, install(t, settingsRequest), cluster, values)
	reloaded := fixtures.ItemsByID(t, fixtures.ReadPage(t, reinstalled, fixtures.Owner, kossettings.PageSettings))
	if got := fixtures.String(reloaded[kossettings.ClusterMaintenanceWindow], "value"); got != windowValue {
		t.Fatalf("window after the reinstall = %q, want the stored %q", got, windowValue)
	}
	if source := fixtures.String(reloaded[kossettings.ClusterMaintenanceWindow], "source"); source != "database" {
		t.Fatalf("window source after the reinstall = %q, want database", source)
	}
}

// TestPackageLifecycle__DigestMismatchInstallsNothing checks the negative face
// of the install gate: the unchanged artifact named with a different digest is
// refused and contributes no page and no setting.
func TestPackageLifecycle__DigestMismatchInstallsNothing(t *testing.T) {
	request := settingsPackage(t, time.Unix(1, 0))
	refused := request
	refused.Package = &extension.Package{
		Reference: request.Package.Reference,
		Digest:    "sha256:" + strings.Repeat("0", 64),
		Content:   request.Package.Content,
	}
	result := component(t, []extension.Request{refused}, componentName)
	if result.Phase != extension.PhaseUnavailable || result.Reason != extension.ReasonDigestMismatch {
		t.Fatalf("component = %s/%s, want unavailable on a digest mismatch", result.Phase, result.Reason)
	}
	registry := install(t, refused)
	if len(registry.Pages()) != 0 || len(registry.Settings()) != 0 {
		t.Fatalf("refused package contributed pages %v settings %v", registry.Pages(), registry.Settings())
	}
}
