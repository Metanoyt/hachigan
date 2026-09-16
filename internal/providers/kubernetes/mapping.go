package kubernetes

import (
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"

	"github.com/hachigan/hachigan/internal/domain"
)

type mappedWorkload struct {
	workload domain.Workload
	appName  string
}

type mappedService struct {
	service domain.Service
	appName string
}

func mapDeployment(item appsv1.Deployment) mappedWorkload {
	desired := int(item.Status.Replicas)
	ready := int(item.Status.ReadyReplicas)
	return mappedWorkload{
		workload: domain.Workload{
			Name:      item.Name,
			Namespace: item.Namespace,
			Kind:      "Deployment",
			Desired:   desired,
			Ready:     ready,
			Health:    domain.DeriveHealth(desired, ready),
		},
		appName: applicationName(item.Labels, item.Name),
	}
}

func mapStatefulSet(item appsv1.StatefulSet) mappedWorkload {
	desired := int(item.Status.Replicas)
	ready := int(item.Status.ReadyReplicas)
	return mappedWorkload{
		workload: domain.Workload{
			Name:      item.Name,
			Namespace: item.Namespace,
			Kind:      "StatefulSet",
			Desired:   desired,
			Ready:     ready,
			Health:    domain.DeriveHealth(desired, ready),
		},
		appName: applicationName(item.Labels, item.Name),
	}
}

func mapDaemonSet(item appsv1.DaemonSet) mappedWorkload {
	desired := int(item.Status.DesiredNumberScheduled)
	ready := int(item.Status.NumberReady)
	return mappedWorkload{
		workload: domain.Workload{
			Name:      item.Name,
			Namespace: item.Namespace,
			Kind:      "DaemonSet",
			Desired:   desired,
			Ready:     ready,
			Health:    domain.DeriveHealth(desired, ready),
		},
		appName: applicationName(item.Labels, item.Name),
	}
}

func mapService(item corev1.Service) mappedService {
	return mappedService{
		service: domain.Service{
			Name:      item.Name,
			Namespace: item.Namespace,
			Type:      string(item.Spec.Type),
			ClusterIP: item.Spec.ClusterIP,
			Ports:     servicePorts(item.Spec.Ports),
		},
		appName: applicationName(item.Labels, item.Name),
	}
}
