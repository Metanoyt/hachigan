package lifecycle

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/hachigan/hachigan/internal/profiles"
)

type runnerFunc func(context.Context, string, ...string) (string, error)

func (f runnerFunc) Run(ctx context.Context, name string, args ...string) (string, error) {
	return f(ctx, name, args...)
}

type fakeNamespaces struct {
	created bool
	removed bool
	ensures int
	deletes int
}

func (f *fakeNamespaces) EnsureManagedNamespace(context.Context, string, string) (bool, error) {
	f.ensures++
	return f.created, nil
}

func (f *fakeNamespaces) DeleteManagedNamespaceIfEmpty(context.Context, string, string) (bool, error) {
	f.deletes++
	return f.removed, nil
}

func TestInstallUsesPinnedChartArgsAndOwnershipLabels(t *testing.T) {
	profile, components := localComponents(t, false)
	call := 0
	runner := runnerFunc(func(_ context.Context, name string, args ...string) (string, error) {
		if name != "helm" {
			t.Fatalf("runner=%q", name)
		}
		call++
		if call == 1 {
			return "[]", nil
		}
		joined := strings.Join(args, " ")
		for _, expected := range []string{"upgrade --install hachigan-prometheus prometheus", "--version 29.47.2", "--repo https://prometheus-community.github.io/helm-charts", "--labels hachigan.dev/managed=true,hachigan.dev/profile=local-dev", "--kubeconfig C:/test/kubeconfig"} {
			if !strings.Contains(joined, expected) {
				t.Errorf("helm args missing %q: %s", expected, joined)
			}
		}
		valuesFile := argValue(args, "--values")
		values, err := os.ReadFile(valuesFile)
		if err != nil {
			t.Fatalf("read generated Helm values: %v", err)
		}
		if !strings.Contains(string(values), "persistentVolume:") {
			t.Fatalf("generated values do not include the profile settings: %s", values)
		}
		return "deployed", nil
	})
	namespaces := &fakeNamespaces{created: true}
	result, err := New(runner, namespaces, "C:/test/kubeconfig").Install(context.Background(), profile, components[:1])
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Steps) != 1 || result.Steps[0].Status != "installed" || !result.NamespaceCreated {
		t.Fatalf("result=%+v", result)
	}
	if namespaces.ensures != 1 || call != 2 {
		t.Fatalf("namespace ensures=%d Helm calls=%d", namespaces.ensures, call)
	}
}

func TestInstallPreservesUnmanagedReleaseCollision(t *testing.T) {
	profile, components := localComponents(t, false)
	namespaces := &fakeNamespaces{}
	runner := runnerFunc(func(_ context.Context, _ string, args ...string) (string, error) {
		if strings.HasPrefix(strings.Join(args, " "), "list ") {
			return `[{"name":"hachigan-prometheus","namespace":"hachigan-observability","status":"deployed"}]`, nil
		}
		return `{}`, nil
	})
	_, err := New(runner, namespaces, "").Install(context.Background(), profile, components[:1])
	if err == nil || !strings.Contains(err.Error(), "not Hachigan-managed") {
		t.Fatalf("collision error=%v", err)
	}
	if namespaces.ensures != 0 {
		t.Fatal("namespace was changed despite an unmanaged release collision")
	}
}

func TestCheckUpgradeRequiresManagedReleaseAndRunsDiff(t *testing.T) {
	profile, components := localComponents(t, false)
	call := 0
	runner := runnerFunc(func(_ context.Context, _ string, args ...string) (string, error) {
		call++
		if call == 1 {
			return `[{"name":"hachigan-prometheus","namespace":"hachigan-observability","status":"deployed","labels":{"hachigan.dev/managed":"true","hachigan.dev/profile":"local-dev"}}]`, nil
		}
		joined := strings.Join(args, " ")
		if !strings.HasPrefix(joined, "diff upgrade hachigan-prometheus") || !strings.Contains(joined, "--version 29.47.2") {
			t.Fatalf("unexpected diff args: %s", joined)
		}
		return "rendered diff", nil
	})
	diff, err := New(runner, nil, "").CheckUpgrade(context.Background(), profile, components[0])
	if err != nil || diff != "rendered diff" {
		t.Fatalf("diff=%q err=%v", diff, err)
	}
}

func TestUpgradeUsesRollbackOnFailure(t *testing.T) {
	profile, components := localComponents(t, false)
	call := 0
	runner := runnerFunc(func(_ context.Context, _ string, args ...string) (string, error) {
		call++
		if call == 1 {
			return `[{"name":"hachigan-prometheus","namespace":"hachigan-observability","labels":{"hachigan.dev/managed":"true","hachigan.dev/profile":"local-dev"}}]`, nil
		}
		if !strings.Contains(strings.Join(args, " "), "--rollback-on-failure") {
			t.Fatal("upgrade missing Helm rollback-on-failure behavior")
		}
		return "upgraded", nil
	})
	result, err := New(runner, &fakeNamespaces{}, "").Upgrade(context.Background(), profile, components[:1])
	if err != nil || len(result.Steps) != 1 || result.Steps[0].Status != "upgraded" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}

func TestUpgradeRejectsUnmanagedReleaseBeforeChangingIt(t *testing.T) {
	profile, components := localComponents(t, false)
	call := 0
	runner := runnerFunc(func(_ context.Context, _ string, args ...string) (string, error) {
		call++
		if strings.HasPrefix(strings.Join(args, " "), "list ") {
			return `[{"name":"hachigan-prometheus","namespace":"hachigan-observability","labels":{"owner":"other"}}]`, nil
		}
		t.Fatal("Helm upgrade ran for an unmanaged release")
		return "", nil
	})
	if _, err := New(runner, &fakeNamespaces{}, "").Upgrade(context.Background(), profile, components[:1]); err == nil {
		t.Fatal("unmanaged release was upgraded")
	}
	if call != 1 {
		t.Fatalf("runner calls=%d", call)
	}
}

func TestManagedComponentsSkipsAbsentOptionalsAndRejectsCollisions(t *testing.T) {
	profile, components := localComponents(t, true)
	components = append(components, profiles.Component{Name: "Tempo", Release: "hachigan-tempo"})
	runner := runnerFunc(func(_ context.Context, _ string, args ...string) (string, error) {
		if strings.HasPrefix(strings.Join(args, " "), "list ") {
			return `[{"name":"hachigan-prometheus","namespace":"hachigan-observability","labels":{"hachigan.dev/managed":"true","hachigan.dev/profile":"local-dev"}}]`, nil
		}
		t.Fatal("unexpected Helm command")
		return "", nil
	})
	manager := New(runner, nil, "")
	managed, err := manager.ManagedComponents(context.Background(), profile, components)
	if err != nil || len(managed) != 1 || managed[0].Name != "Prometheus" {
		t.Fatalf("managed=%v err=%v", managed, err)
	}
}

func TestCheckUpgradeRejectsUnmanagedReleaseBeforeDiff(t *testing.T) {
	profile, components := localComponents(t, false)
	call := 0
	runner := runnerFunc(func(_ context.Context, _ string, args ...string) (string, error) {
		call++
		if strings.HasPrefix(strings.Join(args, " "), "list ") {
			return `[{"name":"hachigan-prometheus","namespace":"hachigan-observability","status":"deployed","labels":{"other":"owner"}}]`, nil
		}
		t.Fatal("diff ran for an unmanaged release")
		return "", nil
	})
	if _, err := New(runner, nil, "").CheckUpgrade(context.Background(), profile, components[0]); err == nil || !strings.Contains(err.Error(), "not marked as managed") {
		t.Fatalf("error=%v", err)
	}
	if call != 1 {
		t.Fatalf("runner calls=%d", call)
	}
}

func TestReleaseInventoryReadsLabelsFromHelmMetadata(t *testing.T) {
	runner := runnerFunc(func(_ context.Context, name string, args ...string) (string, error) {
		joined := strings.Join(args, " ")
		if strings.HasPrefix(joined, "list ") {
			return `[{"name":"hachigan-prometheus","namespace":"hachigan-observability","status":"deployed"}]`, nil
		}
		if strings.Contains(joined, "get metadata hachigan-prometheus") {
			return `{"labels":{"hachigan.dev/managed":"true","hachigan.dev/profile":"local-dev"}}`, nil
		}
		t.Fatalf("unexpected Helm command: %s %s", name, joined)
		return "", nil
	})
	releases, err := New(runner, nil, "").releases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(releases) != 1 || releases[0].Labels[managedLabel] != "true" || releases[0].Labels[profileLabel] != "local-dev" {
		t.Fatalf("release labels were not loaded: %+v", releases)
	}
}

func TestInstallReportsPartialFailureForRetry(t *testing.T) {
	profile, components := localComponents(t, false)
	call := 0
	runner := runnerFunc(func(context.Context, string, ...string) (string, error) {
		call++
		if call == 1 {
			return "[]", nil
		}
		return "chart download failed", errors.New("exit status 1")
	})
	result, err := New(runner, &fakeNamespaces{}, "").Install(context.Background(), profile, components[:1])
	if err == nil {
		t.Fatal("expected component install failure")
	}
	if len(result.Steps) != 1 || result.Steps[0].Status != "failed" || !strings.Contains(result.Steps[0].Detail, "chart download failed") {
		t.Fatalf("failure step not reported: %+v", result.Steps)
	}
}

func TestRemoveUninstallsOnlyManagedReleases(t *testing.T) {
	profile, components := localComponents(t, true)
	var commands []string
	namespaces := &fakeNamespaces{removed: false}
	runner := runnerFunc(func(_ context.Context, name string, args ...string) (string, error) {
		joined := strings.Join(args, " ")
		if strings.HasPrefix(joined, "list ") {
			return `[
  {"name":"hachigan-prometheus","namespace":"hachigan-observability","status":"deployed","labels":{"hachigan.dev/managed":"true","hachigan.dev/profile":"local-dev"}},
  {"name":"hachigan-loki","namespace":"hachigan-observability","status":"deployed"}
]`, nil
		}
		if strings.Contains(joined, "get metadata ") {
			return `{}`, nil
		}
		commands = append(commands, strings.Join(args, " "))
		return "uninstalled", nil
	})
	result, err := New(runner, namespaces, "").Remove(context.Background(), profile, components)
	if err != nil {
		t.Fatal(err)
	}
	if len(commands) != 1 || !strings.Contains(commands[0], "uninstall hachigan-prometheus") {
		t.Fatalf("uninstall commands=%v", commands)
	}
	if len(result.Steps) != 5 || result.Steps[3].Status != "preserved" || namespaces.deletes != 1 {
		t.Fatalf("result=%+v namespace deletes=%d", result, namespaces.deletes)
	}
}

func localComponents(t *testing.T, withGrafana bool) (profiles.Definition, []profiles.Component) {
	t.Helper()
	plan, err := profiles.LocalDevPlan("test-context", withGrafana)
	if err != nil {
		t.Fatal(err)
	}
	components := append([]profiles.Component(nil), plan.Components...)
	components = append(components, plan.Optional...)
	return plan.Profile, components
}

func argValue(args []string, flag string) string {
	for index, arg := range args {
		if arg == flag && index+1 < len(args) {
			return args[index+1]
		}
	}
	return ""
}
