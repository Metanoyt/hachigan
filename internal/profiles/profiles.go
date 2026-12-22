package profiles

import (
	"embed"
	"fmt"
	"io"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed local-dev.yaml
var profileData []byte

//go:embed istio-sidecar.yaml
var istioProfileData []byte

//go:embed dashboards/*.json
var dashboardAssets embed.FS

type Definition struct {
	APIVersion string      `yaml:"apiVersion"`
	Kind       string      `yaml:"kind"`
	Metadata   Metadata    `yaml:"metadata"`
	Spec       ProfileSpec `yaml:"spec"`
}

type Metadata struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
}

type ProfileSpec struct {
	Namespace  string      `yaml:"namespace"`
	Components []Component `yaml:"components"`
}

type Component struct {
	Name        string         `yaml:"name"`
	Optional    bool           `yaml:"optional"`
	Release     string         `yaml:"release"`
	Chart       string         `yaml:"chart"`
	Repository  string         `yaml:"repository"`
	Version     string         `yaml:"version"`
	Scope       string         `yaml:"scope"`
	Resources   []string       `yaml:"resources"`
	Settings    []string       `yaml:"settings"`
	Values      map[string]any `yaml:"values"`
	Service     string         `yaml:"service"`
	ServicePort int            `yaml:"servicePort"`
	LocalPort   int            `yaml:"localPort"`
	Endpoint    string         `yaml:"endpoint"`
	Removal     string         `yaml:"removal"`
}

type Plan struct {
	Profile    Definition
	Context    string
	Components []Component
	Optional   []Component
}

func LocalDevPlan(contextName string, withGrafana bool, includeTempo ...bool) (Plan, error) {
	return LocalDevPlanWithOverride(contextName, withGrafana, len(includeTempo) > 0 && includeTempo[0], "")
}

// LocalDevPlanWithOverride loads the embedded profile and optionally merges a
// version-matched user override. Override maps merge recursively; scalar and
// list values replace the embedded value. Hachigan-owned identity and chart
// coordinates are immutable so overrides cannot redirect lifecycle actions.
func LocalDevPlanWithOverride(contextName string, withGrafana, withTempo bool, overridePath string) (Plan, error) {
	var definition Definition
	if err := yaml.Unmarshal(profileData, &definition); err != nil {
		return Plan{}, fmt.Errorf("decode local-dev profile: %w", err)
	}
	if definition.APIVersion == "" || definition.Kind != "StackProfile" || definition.Metadata.Name != "local-dev" || definition.Metadata.Version == "" || definition.Spec.Namespace == "" {
		return Plan{}, fmt.Errorf("local-dev profile is missing required metadata")
	}
	if overridePath != "" {
		if err := applyOverride(&definition, overridePath); err != nil {
			return Plan{}, err
		}
	}
	plan := Plan{Profile: definition, Context: contextName}
	for _, component := range definition.Spec.Components {
		if err := validateComponent(component); err != nil {
			return Plan{}, err
		}
		selectedOptional := component.Name == "Grafana" && withGrafana || component.Name == "Tempo" && withTempo
		if component.Optional && !selectedOptional {
			plan.Optional = append(plan.Optional, component)
		} else {
			if component.Name == "Alloy" && withTempo {
				if err := addAlloyTraceConfig(&component); err != nil {
					return Plan{}, err
				}
				component.Settings = append(component.Settings, "Local-only security: Alloy sends OTLP to the in-cluster Tempo service with TLS verification disabled; do not use this profile across untrusted networks.")
			}
			if component.Name == "Grafana" {
				if err := addDashboardAssets(&component); err != nil {
					return Plan{}, err
				}
				if withTempo {
					addTempoDataSource(&component)
				}
			}
			plan.Components = append(plan.Components, component)
		}
	}
	return plan, nil
}

func applyOverride(definition *Definition, overridePath string) error {
	data, err := os.ReadFile(overridePath)
	if err != nil {
		return fmt.Errorf("read profile override: %w", err)
	}
	var overlay Definition
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&overlay); err != nil {
		return fmt.Errorf("decode profile override: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("decode profile override: multiple YAML documents are not supported")
		}
		return fmt.Errorf("decode profile override: %w", err)
	}
	if overlay.Spec.Components == nil && overlay.Spec.Namespace == "" {
		return fmt.Errorf("profile override must define at least one component override")
	}
	if overlay.APIVersion != definition.APIVersion || overlay.Kind != definition.Kind || overlay.Metadata.Name != definition.Metadata.Name || overlay.Metadata.Version != definition.Metadata.Version {
		return fmt.Errorf("profile override must match %s %s v%s", definition.Kind, definition.Metadata.Name, definition.Metadata.Version)
	}
	if overlay.Spec.Namespace != "" && overlay.Spec.Namespace != definition.Spec.Namespace {
		return fmt.Errorf("profile override cannot change the managed namespace")
	}
	baseComponents := make(map[string]int, len(definition.Spec.Components))
	for i, component := range definition.Spec.Components {
		baseComponents[component.Name] = i
	}
	for _, override := range overlay.Spec.Components {
		index, ok := baseComponents[override.Name]
		if !ok {
			return fmt.Errorf("profile override references unknown component %q", override.Name)
		}
		base := &definition.Spec.Components[index]
		if override.Release != "" && override.Release != base.Release || override.Chart != "" && override.Chart != base.Chart || override.Repository != "" && override.Repository != base.Repository || override.Scope != "" && override.Scope != base.Scope || override.Removal != "" && override.Removal != base.Removal {
			return fmt.Errorf("profile override cannot change managed identity, chart, scope, or removal behavior for %s", base.Name)
		}
		if override.Version != "" {
			base.Version = override.Version
		}
		if len(override.Resources) > 0 && strings.Join(override.Resources, "\x00") != strings.Join(base.Resources, "\x00") {
			return fmt.Errorf("profile override cannot change resource scope for %s", base.Name)
		}
		if override.Optional != base.Optional || override.Service != "" && override.Service != base.Service || override.ServicePort != 0 && override.ServicePort != base.ServicePort || override.LocalPort != 0 && override.LocalPort != base.LocalPort || override.Endpoint != "" && override.Endpoint != base.Endpoint {
			return fmt.Errorf("profile override cannot change component selection or endpoints for %s", base.Name)
		}
		if len(override.Settings) > 0 {
			return fmt.Errorf("profile override cannot change descriptive settings for %s", base.Name)
		}
		if override.Values != nil {
			base.Values = mergeMaps(base.Values, override.Values)
		}
	}
	return nil
}

func mergeMaps(base, override map[string]any) map[string]any {
	result := make(map[string]any, len(base)+len(override))
	for key, value := range base {
		result[key] = value
	}
	for key, value := range override {
		if child, ok := value.(map[string]any); ok {
			if existing, ok := result[key].(map[string]any); ok {
				result[key] = mergeMaps(existing, child)
				continue
			}
		}
		result[key] = value
	}
	return result
}

func addAlloyTraceConfig(component *Component) error {
	alloy, ok := component.Values["alloy"].(map[string]any)
	if !ok {
		return fmt.Errorf("Alloy profile values are missing")
	}
	configMap, ok := alloy["configMap"].(map[string]any)
	if !ok {
		return fmt.Errorf("Alloy profile config map values are missing")
	}
	content, ok := configMap["content"].(string)
	if !ok {
		return fmt.Errorf("Alloy profile config content is missing")
	}
	configMap["content"] = content + `

otelcol.receiver.otlp "traces" {
  grpc {
    endpoint = "0.0.0.0:4317"
  }
  http {
    endpoint = "0.0.0.0:4318"
  }
  output {
    traces = [otelcol.exporter.otlp.tempo.input]
  }
}

otelcol.exporter.otlp "tempo" {
  client {
    endpoint = "hachigan-tempo.hachigan-observability.svc.cluster.local:4317"
    tls {
      insecure = true
    }
  }
}`
	alloy["extraPorts"] = []any{
		map[string]any{"name": "otlp-grpc", "port": 4317, "targetPort": 4317, "protocol": "TCP"},
		map[string]any{"name": "otlp-http", "port": 4318, "targetPort": 4318, "protocol": "TCP"},
	}
	return nil
}

func IstioPlan(contextName string) (Plan, error) {
	var definition Definition
	if err := yaml.Unmarshal(istioProfileData, &definition); err != nil {
		return Plan{}, fmt.Errorf("decode Istio profile: %w", err)
	}
	if definition.APIVersion == "" || definition.Kind != "StackProfile" || definition.Metadata.Name != "istio-sidecar" || definition.Metadata.Version == "" || definition.Spec.Namespace == "" {
		return Plan{}, fmt.Errorf("Istio sidecar profile is missing required metadata")
	}
	plan := Plan{Profile: definition, Context: contextName}
	for _, component := range definition.Spec.Components {
		if err := validateComponent(component); err != nil {
			return Plan{}, err
		}
		plan.Components = append(plan.Components, component)
	}
	return plan, nil
}

func addTempoDataSource(component *Component) {
	datasourceRoot, ok := component.Values["datasources"].(map[string]any)
	if !ok {
		return
	}
	file, ok := datasourceRoot["datasources.yaml"].(map[string]any)
	if !ok {
		return
	}
	list, ok := file["datasources"].([]any)
	if !ok {
		return
	}
	file["datasources"] = append(list, map[string]any{
		"name": "Tempo", "uid": "hachigan-tempo", "type": "tempo", "access": "proxy",
		"url": "http://hachigan-tempo.hachigan-observability.svc.cluster.local:3200",
	})
}

func addDashboardAssets(component *Component) error {
	providers := map[string]any{"dashboardproviders.yaml": map[string]any{
		"apiVersion": 1,
		"providers": []any{map[string]any{
			"name": "hachigan", "orgId": 1, "folder": "Hachigan", "type": "file",
			"disableDeletion": true, "editable": false,
			"options": map[string]any{"path": "/var/lib/grafana/dashboards/hachigan"},
		}},
	}}
	component.Values["dashboardProviders"] = providers
	dashboards := map[string]any{}
	assets, err := DashboardAssets()
	if err != nil {
		return err
	}
	for asset, data := range assets {
		dashboards[asset] = map[string]any{"json": string(data)}
	}
	component.Values["dashboards"] = map[string]any{"hachigan": dashboards}
	return nil
}

// DashboardAssets returns the maintained dashboard JSON keyed by its filename
// without the extension. The returned byte slices are copies owned by callers.
func DashboardAssets() (map[string][]byte, error) {
	entries, err := dashboardAssets.ReadDir("dashboards")
	if err != nil {
		return nil, fmt.Errorf("list Grafana dashboards: %w", err)
	}
	assets := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := dashboardAssets.ReadFile("dashboards/" + entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read Grafana dashboard %s: %w", entry.Name(), err)
		}
		name := strings.TrimSuffix(entry.Name(), ".json")
		assets[name] = append([]byte(nil), data...)
	}
	if len(assets) == 0 {
		return nil, fmt.Errorf("no Grafana dashboard assets are embedded")
	}
	return assets, nil
}

func validateComponent(component Component) error {
	if component.Name == "" || component.Release == "" || component.Chart == "" || component.Repository == "" || component.Version == "" || component.Scope == "" || component.Removal == "" {
		return fmt.Errorf("local-dev profile contains an incomplete component")
	}
	if len(component.Resources) == 0 {
		return fmt.Errorf("local-dev profile component %s has no resource scope", component.Name)
	}
	return nil
}

func (p Plan) WriteTo(w io.Writer) {
	fmt.Fprintf(w, "Profile: %s v%s\n", p.Profile.Metadata.Name, p.Profile.Metadata.Version)
	contextName := p.Context
	if contextName == "" {
		contextName = "unknown (no active kubeconfig context available)"
	}
	fmt.Fprintf(w, "Target context: %s\n", contextName)
	fmt.Fprintf(w, "Target namespace: %s (create if missing)\n", p.Profile.Spec.Namespace)
	fmt.Fprintln(w, "Planned changes:")
	fmt.Fprintln(w, "  - Create the target namespace only if it does not already exist.")
	for _, component := range p.Components {
		writeComponent(w, component, p.Profile.Spec.Namespace, "Planned")
	}
	if len(p.Optional) > 0 {
		fmt.Fprintln(w, "Optional components not selected:")
		for _, component := range p.Optional {
			writeComponent(w, component, p.Profile.Spec.Namespace, "Optional")
		}
	}
	fmt.Fprintln(w, "Removal:")
	fmt.Fprintln(w, "  - Remove only the planned Hachigan-managed releases and their release-owned resources; leave unselected optional components untouched.")
	fmt.Fprintln(w, "  - Remove the namespace only if Hachigan created it and it is empty after release cleanup.")
	fmt.Fprintln(w, "  - Local telemetry data is disposable and may be lost on restart or removal.")
	fmt.Fprintln(w, "Preview only: this plan does not apply changes or run commands.")
}

func (p Plan) WriteRemovalTo(w io.Writer) {
	fmt.Fprintf(w, "Removal review: profile %s v%s\n", p.Profile.Metadata.Name, p.Profile.Metadata.Version)
	contextName := p.Context
	if contextName == "" {
		contextName = "unknown (no active kubeconfig context available)"
	}
	fmt.Fprintf(w, "Target context: %s\n", contextName)
	fmt.Fprintf(w, "Target namespace: %s\n", p.Profile.Spec.Namespace)
	fmt.Fprintln(w, "Release candidates:")
	for _, component := range append(append([]Component(nil), p.Components...), p.Optional...) {
		fmt.Fprintf(w, "  - %s (%s)\n", component.Release, component.Name)
	}
	fmt.Fprintln(w, "Only releases labeled as managed by this Hachigan profile will be removed; all other releases and non-empty or externally-owned namespaces will be preserved.")
	fmt.Fprintln(w, "Preview only: confirmation is required before any removal.")
}

func writeComponent(w io.Writer, component Component, namespace, kind string) {
	fmt.Fprintf(w, "  %s: %s\n", kind, component.Name)
	fmt.Fprintf(w, "    Helm release: %s (namespace %s)\n", component.Release, namespace)
	fmt.Fprintf(w, "    Chart: %s@%s\n", component.Chart, component.Version)
	fmt.Fprintf(w, "    Repository: %s\n", component.Repository)
	fmt.Fprintf(w, "    Scope: %s\n", component.Scope)
	fmt.Fprintln(w, "    Resources:")
	for _, resource := range component.Resources {
		fmt.Fprintf(w, "      - %s\n", resource)
	}
	for _, setting := range component.Settings {
		fmt.Fprintf(w, "    Setting: %s\n", setting)
	}
	if len(component.Values) > 0 {
		encoded, err := yaml.Marshal(component.Values)
		if err == nil {
			fmt.Fprintln(w, "    Helm values:")
			for _, line := range strings.Split(strings.TrimSpace(string(encoded)), "\n") {
				fmt.Fprintf(w, "      %s\n", line)
			}
		}
	}
	if component.Endpoint != "" {
		fmt.Fprintf(w, "    Local endpoint: %s\n", component.Endpoint)
		fmt.Fprintf(w, "    Port-forward expectation: service %s port %d to localhost:%d\n", component.Service, component.ServicePort, component.LocalPort)
	}
	fmt.Fprintf(w, "    Removal: %s\n", component.Removal)
}
