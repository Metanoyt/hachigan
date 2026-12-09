package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/hachigan/hachigan/internal/profiles"
)

const managedLabel = "hachigan.dev/managed"
const profileLabel = "hachigan.dev/profile"

type Runner interface {
	Run(context.Context, string, ...string) (string, error)
}

type NamespaceManager interface {
	EnsureManagedNamespace(context.Context, string, string) (bool, error)
	DeleteManagedNamespaceIfEmpty(context.Context, string, string) (bool, error)
}

type Manager struct {
	runner     Runner
	namespace  NamespaceManager
	kubeconfig string
}

type Release struct {
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Status    string            `json:"status"`
	Labels    map[string]string `json:"labels"`
}

type Step struct {
	Component string
	Release   string
	Status    string
	Detail    string
}

type Result struct {
	Steps            []Step
	NamespaceCreated bool
	NamespaceRemoved bool
}

func New(runner Runner, namespace NamespaceManager, kubeconfig string) Manager {
	if runner == nil {
		runner = ExecRunner{}
	}
	return Manager{runner: runner, namespace: namespace, kubeconfig: kubeconfig}
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(output)), err
}

func (m Manager) CheckInstall(ctx context.Context, profile profiles.Definition, components []profiles.Component) error {
	if m.namespace == nil {
		return errors.New("Kubernetes namespace manager is required")
	}
	if len(components) == 0 {
		return errors.New("profile has no components selected for installation")
	}
	releases, err := m.releases(ctx)
	if err != nil {
		return err
	}
	return checkNameCollisions(releases, profile, components)
}

func (m Manager) CheckRemove(ctx context.Context) error {
	_, err := m.releases(ctx)
	return err
}

// CheckUpgrade requires an existing Hachigan-owned release and asks Helm to
// render a server-aware diff when the diff plugin is available. It makes no
// cluster changes; the returned text is suitable for a user review.
func (m Manager) CheckUpgrade(ctx context.Context, profile profiles.Definition, component profiles.Component) (string, error) {
	releases, err := m.releases(ctx)
	if err != nil {
		return "", err
	}
	release, ok := findRelease(releases, component.Release, profile.Spec.Namespace)
	if !ok {
		return "", fmt.Errorf("%s release is not installed in %s; use install to create it", component.Name, profile.Spec.Namespace)
	}
	if !ownedBy(release, profile) {
		return "", fmt.Errorf("%s release is not marked as managed by this Hachigan profile", component.Name)
	}
	values, err := yaml.Marshal(component.Values)
	if err != nil {
		return "", err
	}
	file, err := os.CreateTemp("", "hachigan-upgrade-review-*.yaml")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(values); err != nil {
		file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	args := []string{"diff", "upgrade", component.Release, path.Base(component.Chart), "--repo", component.Repository, "--version", component.Version, "--namespace", profile.Spec.Namespace, "--reset-values", "--values", file.Name()}
	args = m.withKubeconfig(args)
	output, err := m.runner.Run(ctx, "helm", args...)
	if err != nil {
		return output, fmt.Errorf("review upgrade for %s (requires helm-diff): %w", component.Name, err)
	}
	if strings.TrimSpace(output) == "" {
		output = "No rendered changes."
	}
	return output, nil
}

// CheckManagedRelease requires a release to exist and carry this profile's
// ownership labels before a namespace scope operation can depend on it.
func (m Manager) CheckManagedRelease(ctx context.Context, profile profiles.Definition, component profiles.Component) error {
	releases, err := m.releases(ctx)
	if err != nil {
		return err
	}
	release, found := findRelease(releases, component.Release, profile.Spec.Namespace)
	if !found {
		return fmt.Errorf("%s release is not installed in %s", component.Name, profile.Spec.Namespace)
	}
	if !ownedBy(release, profile) {
		return fmt.Errorf("%s release is not marked as managed by this Hachigan profile", component.Name)
	}
	return nil
}

func (m Manager) Install(ctx context.Context, profile profiles.Definition, components []profiles.Component) (Result, error) {
	var result Result
	if err := m.CheckInstall(ctx, profile, components); err != nil {
		return result, err
	}
	created, err := m.namespace.EnsureManagedNamespace(ctx, profile.Spec.Namespace, profile.Metadata.Name)
	if err != nil {
		return result, err
	}
	result.NamespaceCreated = created
	for _, component := range components {
		output, err := m.upgrade(ctx, profile, component)
		if err != nil {
			result.Steps = append(result.Steps, Step{Component: component.Name, Release: component.Release, Status: "failed", Detail: commandDetail(output, err)})
			return result, fmt.Errorf("install %s failed: %w", component.Name, err)
		}
		result.Steps = append(result.Steps, Step{Component: component.Name, Release: component.Release, Status: "installed", Detail: output})
	}
	return result, nil
}

// Upgrade applies only reviewed changes to already-owned releases. Callers
// must complete CheckUpgrade for every component before invoking this method.
func (m Manager) Upgrade(ctx context.Context, profile profiles.Definition, components []profiles.Component) (Result, error) {
	var result Result
	releases, err := m.releases(ctx)
	if err != nil {
		return result, err
	}
	for _, component := range components {
		release, found := findRelease(releases, component.Release, profile.Spec.Namespace)
		if !found || !ownedBy(release, profile) {
			return result, fmt.Errorf("%s release is absent or is not marked as managed by this Hachigan profile", component.Name)
		}
		output, err := m.upgrade(ctx, profile, component)
		if err != nil {
			result.Steps = append(result.Steps, Step{Component: component.Name, Release: component.Release, Status: "failed", Detail: commandDetail(output, err)})
			return result, fmt.Errorf("upgrade %s failed: %w", component.Name, err)
		}
		result.Steps = append(result.Steps, Step{Component: component.Name, Release: component.Release, Status: "upgraded", Detail: output})
	}
	return result, nil
}

// ManagedComponents returns only the selected components whose releases are
// present and owned by this profile. An unmanaged release with a matching
// name is an error, never an implicit upgrade/removal candidate.
func (m Manager) ManagedComponents(ctx context.Context, profile profiles.Definition, components []profiles.Component) ([]profiles.Component, error) {
	releases, err := m.releases(ctx)
	if err != nil {
		return nil, err
	}
	managed := make([]profiles.Component, 0, len(components))
	for _, component := range components {
		release, found := findRelease(releases, component.Release, profile.Spec.Namespace)
		if !found {
			continue
		}
		if !ownedBy(release, profile) {
			return nil, fmt.Errorf("release %s already exists in %s and is not Hachigan-managed", component.Release, profile.Spec.Namespace)
		}
		managed = append(managed, component)
	}
	return managed, nil
}

func (m Manager) Remove(ctx context.Context, profile profiles.Definition, components []profiles.Component) (Result, error) {
	var result Result
	releases, err := m.releases(ctx)
	if err != nil {
		return result, err
	}
	for index := len(components) - 1; index >= 0; index-- {
		component := components[index]
		release, ok := findRelease(releases, component.Release, profile.Spec.Namespace)
		if !ok {
			result.Steps = append(result.Steps, Step{Component: component.Name, Release: component.Release, Status: "absent"})
			continue
		}
		if !ownedBy(release, profile) {
			result.Steps = append(result.Steps, Step{Component: component.Name, Release: component.Release, Status: "preserved", Detail: "release is not marked as Hachigan-managed"})
			continue
		}
		args := []string{"uninstall", component.Release, "--namespace", profile.Spec.Namespace, "--wait", "--timeout", "5m"}
		args = m.withKubeconfig(args)
		output, err := m.runner.Run(ctx, "helm", args...)
		if err != nil {
			result.Steps = append(result.Steps, Step{Component: component.Name, Release: component.Release, Status: "failed", Detail: commandDetail(output, err)})
			return result, fmt.Errorf("remove %s failed: %w", component.Name, err)
		}
		result.Steps = append(result.Steps, Step{Component: component.Name, Release: component.Release, Status: "removed", Detail: output})
	}
	if m.namespace != nil {
		removed, err := m.namespace.DeleteManagedNamespaceIfEmpty(ctx, profile.Spec.Namespace, profile.Metadata.Name)
		if err != nil {
			return result, err
		}
		result.NamespaceRemoved = removed
	}
	return result, nil
}

func checkNameCollisions(releases []Release, profile profiles.Definition, components []profiles.Component) error {
	for _, component := range components {
		if existing, ok := findRelease(releases, component.Release, profile.Spec.Namespace); ok && !ownedBy(existing, profile) {
			return fmt.Errorf("release %s already exists in %s and is not Hachigan-managed; it will be left unchanged", component.Release, profile.Spec.Namespace)
		}
	}
	return nil
}

func (m Manager) releases(ctx context.Context) ([]Release, error) {
	// Helm 4 lists every release status by default; Helm 3 also does so unless
	// a status filter is supplied. --all was removed in Helm 4.
	args := m.withKubeconfig([]string{"list", "--all-namespaces", "--output", "json"})
	output, err := m.runner.Run(ctx, "helm", args...)
	if err != nil {
		return nil, fmt.Errorf("list Helm releases: %w: %s", err, output)
	}
	var releases []Release
	if err := json.Unmarshal([]byte(output), &releases); err != nil {
		return nil, fmt.Errorf("decode Helm release inventory: %w", err)
	}
	// Helm 4 omits release labels from `helm list --output json`, although
	// they remain available from `helm get metadata`. Ownership checks must
	// never treat a Hachigan release as an unmanaged collision (or vice versa).
	for index := range releases {
		if len(releases[index].Labels) > 0 {
			continue
		}
		metadataArgs := m.withKubeconfig([]string{"get", "metadata", releases[index].Name, "--namespace", releases[index].Namespace, "--output", "json"})
		metadata, err := m.runner.Run(ctx, "helm", metadataArgs...)
		if err != nil {
			return nil, fmt.Errorf("read Helm metadata for release %s in %s: %w: %s", releases[index].Name, releases[index].Namespace, err, metadata)
		}
		var details Release
		if err := json.Unmarshal([]byte(metadata), &details); err != nil {
			return nil, fmt.Errorf("decode Helm metadata for release %s in %s: %w", releases[index].Name, releases[index].Namespace, err)
		}
		releases[index].Labels = details.Labels
	}
	return releases, nil
}

func findRelease(releases []Release, name, namespace string) (Release, bool) {
	for _, release := range releases {
		if release.Name == name && release.Namespace == namespace {
			return release, true
		}
	}
	return Release{}, false
}

func ownedBy(release Release, profile profiles.Definition) bool {
	return release.Labels[managedLabel] == "true" && release.Labels[profileLabel] == profile.Metadata.Name
}

func (m Manager) upgrade(ctx context.Context, profile profiles.Definition, component profiles.Component) (string, error) {
	values, err := yaml.Marshal(component.Values)
	if err != nil {
		return "", fmt.Errorf("encode values for %s: %w", component.Name, err)
	}
	file, err := os.CreateTemp("", "hachigan-values-*.yaml")
	if err != nil {
		return "", fmt.Errorf("create values file for %s: %w", component.Name, err)
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(values); err != nil {
		file.Close()
		return "", fmt.Errorf("write values for %s: %w", component.Name, err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("close values for %s: %w", component.Name, err)
	}
	args := []string{
		"upgrade", "--install", component.Release, path.Base(component.Chart),
		"--repo", component.Repository,
		"--version", component.Version,
		"--namespace", profile.Spec.Namespace,
		"--wait", "--timeout", "5m", "--reset-values", "--rollback-on-failure",
		"--labels", managedLabel + "=true," + profileLabel + "=" + profile.Metadata.Name,
		"--values", file.Name(),
	}
	args = m.withKubeconfig(args)
	return m.runner.Run(ctx, "helm", args...)
}

func (m Manager) withKubeconfig(args []string) []string {
	if m.kubeconfig != "" {
		args = append(args, "--kubeconfig", m.kubeconfig)
	}
	return args
}

func (r Result) WriteTo(w io.Writer) {
	if len(r.Steps) == 0 {
		fmt.Fprintln(w, "No release changes were needed.")
	}
	for _, step := range r.Steps {
		fmt.Fprintf(w, "%s: %s (%s)", step.Component, step.Status, step.Release)
		if step.Detail != "" {
			fmt.Fprintf(w, " — %s", step.Detail)
		}
		fmt.Fprintln(w)
	}
	if r.NamespaceCreated {
		fmt.Fprintln(w, "Created the Hachigan-managed profile namespace.")
	}
	if r.NamespaceRemoved {
		fmt.Fprintln(w, "Removed the empty Hachigan-managed profile namespace.")
	}
}

func commandDetail(output string, err error) string {
	if output == "" {
		return err.Error()
	}
	return output
}
