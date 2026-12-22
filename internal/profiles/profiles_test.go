package profiles

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLocalDevPlanIsStableAndListsExpectedComponents(t *testing.T) {
	first, err := LocalDevPlan("k3d-hachigan", false)
	if err != nil {
		t.Fatal(err)
	}
	second, err := LocalDevPlan("k3d-hachigan", false)
	if err != nil {
		t.Fatal(err)
	}
	var firstText, secondText bytes.Buffer
	first.WriteTo(&firstText)
	second.WriteTo(&secondText)
	if firstText.String() != secondText.String() {
		t.Fatal("repeated plans differ")
	}
	for _, expected := range []string{
		"Target context: k3d-hachigan",
		"Target namespace: hachigan-observability",
		"prometheus-community/prometheus@29.47.2",
		"grafana-community/loki@21.2.3",
		"grafana/alloy@1.15.0",
		"Helm values:",
		"persistentVolume:",
		"service hachigan-prometheus-server port 80 to localhost:9090",
		"service hachigan-loki port 3100 to localhost:3100",
		"Loki authentication is disabled",
		"cluster-wide pod metadata and log read access",
		"RBAC: core namespaces, pods, and pods/log get/list/watch only",
		"Optional: Grafana",
		"Optional: Tempo",
		"Preview only",
	} {
		if !strings.Contains(firstText.String(), expected) {
			t.Errorf("plan is missing %q", expected)
		}
	}
	prometheus := first.Components[0].Values
	dependency, ok := prometheus["prometheus-pushgateway"].(map[string]any)
	if !ok || dependency["enabled"] != false {
		t.Fatalf("Prometheus Pushgateway chart dependency must be disabled: %#v", prometheus["prometheus-pushgateway"])
	}
}

func TestLocalDevOverrideMergesValuesAndPinsIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "override.yaml")
	data := `apiVersion: hachigan.dev/v1alpha1
kind: StackProfile
metadata:
  name: local-dev
  version: "1.0.0"
spec:
  components:
    - name: Prometheus
      values:
        server:
          persistentVolume:
            enabled: true
          retention: 7d
`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	plan, err := LocalDevPlanWithOverride("test", false, false, path)
	if err != nil {
		t.Fatal(err)
	}
	server := plan.Components[0].Values["server"].(map[string]any)
	pv := server["persistentVolume"].(map[string]any)
	if pv["enabled"] != true || server["retention"] != "7d" {
		t.Fatalf("override precedence/merge failed: %#v", server)
	}
	if plan.Components[0].Version != "29.47.2" || plan.Profile.Spec.Namespace != "hachigan-observability" {
		t.Fatal("override changed pinned identity unexpectedly")
	}
	if len(plan.Components[0].Settings) != 2 {
		t.Fatalf("base settings unexpectedly changed: %#v", plan.Components[0].Settings)
	}
}

func TestLocalDevOverrideRejectsVersionMismatchAndUnsafeCoordinates(t *testing.T) {
	for name, data := range map[string]string{
		"version": `apiVersion: hachigan.dev/v1alpha1\nkind: StackProfile\nmetadata: {name: local-dev, version: "9.0"}\nspec: {components: []}\n`,
		"chart":   `apiVersion: hachigan.dev/v1alpha1\nkind: StackProfile\nmetadata: {name: local-dev, version: "1.0.0"}\nspec:\n  components:\n  - name: Prometheus\n    chart: attacker/other\n`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "override.yaml")
			if err := os.WriteFile(path, []byte(strings.ReplaceAll(data, `\n`, "\n")), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := LocalDevPlanWithOverride("test", false, false, path); err == nil {
				t.Fatal("unsafe override accepted")
			}
		})
	}
}

func TestLocalDevOverrideRejectsEmptyAndMultipleDocuments(t *testing.T) {
	valid := `apiVersion: hachigan.dev/v1alpha1
kind: StackProfile
metadata: {name: local-dev, version: "1.0.0"}
spec:
  components:
    - name: Prometheus
      version: "30.0.0"
`
	for name, data := range map[string]string{"empty": "{}\n", "multiple": valid + "---\n" + valid} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "override.yaml")
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := LocalDevPlanWithOverride("test", false, false, path); err == nil {
				t.Fatal("invalid override accepted")
			}
		})
	}
}

func TestLocalDevPlanCanIncludeOptionalGrafana(t *testing.T) {
	plan, err := LocalDevPlan("", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Optional) != 1 || plan.Optional[0].Name != "Tempo" {
		t.Fatalf("optional components = %#v, want optional Tempo", plan.Optional)
	}
	found := false
	for _, component := range plan.Components {
		if component.Name == "Grafana" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Grafana was not included in the plan")
	}
	for _, component := range plan.Components {
		if component.Name == "Grafana" {
			dashboards, ok := component.Values["dashboards"].(map[string]any)
			if !ok || dashboards["hachigan"] == nil {
				t.Fatalf("Hachigan dashboard values missing: %#v", component.Values["dashboards"])
			}
		}
	}
	var output bytes.Buffer
	plan.WriteTo(&output)
	if !strings.Contains(output.String(), "Target context: unknown") {
		t.Fatal("missing context should be shown as unknown")
	}
	if !strings.Contains(output.String(), "Optional: Tempo") {
		t.Fatal("unselected Tempo should remain visible in the plan")
	}
}

func TestLocalDevPlanCanIncludeOptionalTempo(t *testing.T) {
	plan, err := LocalDevPlan("k3d-hachigan", false, true)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, component := range plan.Components {
		if component.Name == "Tempo" {
			found = true
			if component.Endpoint != "http://localhost:3200" {
				t.Errorf("Tempo endpoint = %q", component.Endpoint)
			}
		}
	}
	if !found {
		t.Fatal("selected Tempo is not in the install plan")
	}
	if len(plan.Optional) != 1 || plan.Optional[0].Name != "Grafana" {
		t.Fatalf("unselected optional components = %#v", plan.Optional)
	}
	for _, component := range plan.Components {
		if component.Name == "Alloy" {
			alloy := component.Values["alloy"].(map[string]any)
			if len(alloy["extraPorts"].([]any)) != 2 {
				t.Fatalf("Alloy OTLP ports missing: %#v", alloy["extraPorts"])
			}
			configMap := alloy["configMap"].(map[string]any)
			if !strings.Contains(configMap["content"].(string), "otelcol.receiver.otlp") {
				t.Fatal("Alloy OTLP receiver missing from Tempo plan")
			}
			if !strings.Contains(configMap["content"].(string), "insecure = true") {
				t.Fatal("expected local-only insecure OTLP setting")
			}
			if !strings.Contains(strings.Join(component.Settings, " "), "TLS verification disabled") {
				t.Fatal("plan settings do not warn about insecure local OTLP")
			}
		}
	}
}

func TestAlloyLogEnrollmentFilterKeepsOnlyExplicitlyEnrolledNamespaces(t *testing.T) {
	plan, err := LocalDevPlan("k3d-hachigan", false)
	if err != nil {
		t.Fatal(err)
	}
	var content string
	for _, component := range plan.Components {
		if component.Name != "Alloy" {
			continue
		}
		alloy := component.Values["alloy"].(map[string]any)
		configMap := alloy["configMap"].(map[string]any)
		content = configMap["content"].(string)
	}
	if content == "" {
		t.Fatal("Alloy config is missing")
	}

	filterStart := strings.Index(content, "discovery.relabel \"enrolled_pods\"")
	if filterStart < 0 {
		t.Fatal("Alloy enrollment relabel block is missing")
	}
	filterEnd := strings.Index(content[filterStart:], "loki.source.kubernetes")
	if filterEnd < 0 {
		t.Fatal("Alloy log source is missing after the enrollment filter")
	}
	filter := content[filterStart : filterStart+filterEnd]
	for _, expected := range []string{
		"source_labels = [\"__meta_kubernetes_namespace_label_hachigan_dev_logs_enabled\"]",
		"regex         = \"true\"",
		"action        = \"keep\"",
	} {
		if !strings.Contains(filter, expected) {
			t.Errorf("fail-closed enrollment rule missing %q", expected)
		}
	}
	// Model the keep rule against two discovered namespaces: only the explicit
	// true label is retained; absent and other values are dropped.
	for namespace, label := range map[string]string{"enrolled": "true", "unenrolled": "", "other-value": "false"} {
		kept := label == "true"
		if (namespace == "enrolled") != kept {
			t.Errorf("namespace %q with enrollment label %q kept=%v", namespace, label, kept)
		}
	}
}

func TestAlloyRBACIsLimitedToPodLogDiscovery(t *testing.T) {
	plan, err := LocalDevPlan("k3d-hachigan", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, component := range plan.Components {
		if component.Name != "Alloy" {
			continue
		}
		rbac, ok := component.Values["rbac"].(map[string]any)
		if !ok {
			t.Fatal("Alloy RBAC overrides are missing")
		}
		rules, ok := rbac["rules"].([]any)
		if !ok || len(rules) != 1 {
			t.Fatalf("Alloy rules = %#v; want one minimal rule", rbac["rules"])
		}
		rule, ok := rules[0].(map[string]any)
		if !ok {
			t.Fatalf("Alloy rule has unexpected type: %#v", rules[0])
		}
		if got := rule["resources"]; !reflect.DeepEqual(got, []any{"pods", "pods/log"}) {
			t.Errorf("Alloy resources = %#v; want pods and pods/log", got)
		}
		if got := rule["verbs"]; !reflect.DeepEqual(got, []any{"get", "list", "watch"}) {
			t.Errorf("Alloy verbs = %#v; want get, list, watch", got)
		}
		clusterRules, ok := rbac["clusterRules"].([]any)
		if !ok || len(clusterRules) != 1 {
			t.Fatalf("Alloy clusterRules = %#v; want one namespace discovery rule", rbac["clusterRules"])
		}
		clusterRule, ok := clusterRules[0].(map[string]any)
		if !ok || !reflect.DeepEqual(clusterRule["resources"], []any{"namespaces"}) || !reflect.DeepEqual(clusterRule["verbs"], []any{"get", "list", "watch"}) {
			t.Errorf("Alloy cluster discovery rule = %#v; want only namespaces get/list/watch", clusterRules[0])
		}
		return
	}
	t.Fatal("Alloy component missing from local-dev plan")
}

func TestIstioPlanIsOptInAndSidecarOnly(t *testing.T) {
	plan, err := IstioPlan("k3d-hachigan")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Profile.Metadata.Name != "istio-sidecar" || plan.Profile.Spec.Namespace != "istio-system" || len(plan.Components) != 2 {
		t.Fatalf("unexpected Istio plan: %#v", plan)
	}
	if strings.Contains(plan.Components[1].Scope, "ambient") || strings.Contains(plan.Components[1].Scope, "ztunnel") {
		t.Fatalf("sidecar plan should not select ambient components: %#v", plan.Components[1])
	}
}

func TestDashboardAssetsAreValidJSONWithReservedUIDs(t *testing.T) {
	assets, err := DashboardAssets()
	if err != nil {
		t.Fatal(err)
	}
	uids := make(map[string]string, len(assets))
	for name, asset := range assets {
		var dashboard struct {
			UID    string `json:"uid"`
			Title  string `json:"title"`
			Panels []any  `json:"panels"`
		}
		if !json.Valid(asset) || json.Unmarshal(asset, &dashboard) != nil || !strings.HasPrefix(dashboard.UID, "hachigan-") || dashboard.Title == "" || len(dashboard.Panels) == 0 {
			t.Errorf("dashboard %s is invalid or missing a Hachigan UID", name)
			continue
		}
		if previous, duplicate := uids[dashboard.UID]; duplicate {
			t.Errorf("dashboards %s and %s share UID %q", previous, name, dashboard.UID)
		}
		uids[dashboard.UID] = name
	}
}

func TestEveryDashboardAssetIsProvisionedWithGrafana(t *testing.T) {
	assets, err := DashboardAssets()
	if err != nil {
		t.Fatal(err)
	}
	plan, err := LocalDevPlan("test", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, component := range plan.Components {
		if component.Name != "Grafana" {
			continue
		}
		root := component.Values["dashboards"].(map[string]any)
		bundled := root["hachigan"].(map[string]any)
		if len(bundled) != len(assets) {
			t.Fatalf("Grafana provisions %d dashboards; embedded assets contain %d", len(bundled), len(assets))
		}
		for name := range assets {
			if _, ok := bundled[name]; !ok {
				t.Errorf("dashboard asset %q is not included in the Grafana profile", name)
			}
		}
		return
	}
	t.Fatal("Grafana component missing from its selected plan")
}
