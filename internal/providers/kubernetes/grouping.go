package kubernetes

const (
	labelAppKubernetesName = "app.kubernetes.io/name"
	labelApp               = "app"
)

// applicationName resolves the application name from labels or falls back to a default value.
// Inputs:
//   - labels: map of resource labels from Kubernetes
//   - fallback: default application name if labels are not set/recognized
// Outputs:
//   - string: the resolved application name
func applicationName(labels map[string]string, fallback string) string {
	if labels != nil {
		if value := labels[labelAppKubernetesName]; value != "" {
			return value
		}
		if value := labels[labelApp]; value != "" {
			return value
		}
	}
	return fallback
}
