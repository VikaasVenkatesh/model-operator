package controller

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	mlv1alpha1 "github.com/VikaasVenkatesh/model-operator/api/v1alpha1"
)

// ModelDeploymentReconciler reconciles a ModelDeployment object into a
// child Deployment (the serving pods) and Service (stable endpoint).
type ModelDeploymentReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=ml.example.com,resources=modeldeployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=ml.example.com,resources=modeldeployments/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch;create;update;patch;delete

// Reconcile drives the actual cluster state toward the state declared in a
// ModelDeployment. It is level-triggered: it runs on any change to the CR or
// its owned children and always converges from scratch.
func (r *ModelDeploymentReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var md mlv1alpha1.ModelDeployment
	if err := r.Get(ctx, req.NamespacedName, &md); err != nil {
		// Deleted CRs need no cleanup: owner references garbage-collect the
		// child Deployment and Service automatically.
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	deploy, err := r.reconcileDeployment(ctx, &md)
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("reconciling Deployment: %w", err)
	}

	if err := r.reconcileService(ctx, &md); err != nil {
		return ctrl.Result{}, fmt.Errorf("reconciling Service: %w", err)
	}

	if err := r.updateStatus(ctx, &md, deploy); err != nil {
		if errors.IsConflict(err) {
			// Stale read; requeue and retry with a fresh object.
			return ctrl.Result{Requeue: true}, nil
		}
		return ctrl.Result{}, fmt.Errorf("updating status: %w", err)
	}

	logger.Info("reconciled", "model", md.Spec.ModelName,
		"available", deploy.Status.AvailableReplicas)
	return ctrl.Result{}, nil
}

func (r *ModelDeploymentReconciler) reconcileDeployment(ctx context.Context, md *mlv1alpha1.ModelDeployment) (*appsv1.Deployment, error) {
	labels := selectorLabels(md)

	deploy := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: md.Name, Namespace: md.Namespace},
	}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, deploy, func() error {
		deploy.Spec.Replicas = md.Spec.Replicas
		deploy.Spec.Selector = &metav1.LabelSelector{MatchLabels: labels}
		deploy.Spec.Template.ObjectMeta.Labels = labels
		deploy.Spec.Template.ObjectMeta.Annotations = podAnnotations(md)

		env := append([]corev1.EnvVar{{
			Name:  "MODEL_NAME",
			Value: md.Spec.ModelName,
		}}, md.Spec.Env...)

		container := corev1.Container{
			Name:  "model-server",
			Image: md.Spec.Image,
			Args:  md.Spec.Args,
			Ports: []corev1.ContainerPort{{
				Name:          "http",
				ContainerPort: md.Spec.Port,
			}},
			Env:            env,
			Resources:      md.Spec.Resources,
			ReadinessProbe: md.Spec.ReadinessProbe,
		}

		var volumes []corev1.Volume
		if md.Spec.SharedMemorySize != nil {
			volumes = append(volumes, corev1.Volume{
				Name: "dshm",
				VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{
					Medium:    corev1.StorageMediumMemory,
					SizeLimit: md.Spec.SharedMemorySize,
				}},
			})
			container.VolumeMounts = []corev1.VolumeMount{{Name: "dshm", MountPath: "/dev/shm"}}
		}

		deploy.Spec.Template.Spec.Containers = []corev1.Container{container}
		deploy.Spec.Template.Spec.Volumes = volumes
		return controllerutil.SetControllerReference(md, deploy, r.Scheme)
	})
	return deploy, err
}

// podAnnotations returns Prometheus scrape annotations when the model
// server exposes metrics, or nil.
func podAnnotations(md *mlv1alpha1.ModelDeployment) map[string]string {
	if md.Spec.MetricsPath == "" {
		return nil
	}
	return map[string]string{
		"prometheus.io/scrape": "true",
		"prometheus.io/port":   fmt.Sprintf("%d", md.Spec.Port),
		"prometheus.io/path":   md.Spec.MetricsPath,
	}
}

func (r *ModelDeploymentReconciler) reconcileService(ctx context.Context, md *mlv1alpha1.ModelDeployment) error {
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: md.Name, Namespace: md.Namespace},
	}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		svc.Spec.Selector = selectorLabels(md)
		svc.Spec.Ports = []corev1.ServicePort{{
			Name:       "http",
			Port:       80,
			TargetPort: intstr.FromInt32(md.Spec.Port),
		}}
		return controllerutil.SetControllerReference(md, svc, r.Scheme)
	})
	return err
}

func (r *ModelDeploymentReconciler) updateStatus(ctx context.Context, md *mlv1alpha1.ModelDeployment, deploy *appsv1.Deployment) error {
	desired := int32(1)
	if md.Spec.Replicas != nil {
		desired = *md.Spec.Replicas
	}
	available := deploy.Status.AvailableReplicas

	md.Status.AvailableReplicas = available
	md.Status.MetricsEndpoint = ""
	if md.Spec.MetricsPath != "" {
		md.Status.MetricsEndpoint = fmt.Sprintf("http://%s.%s.svc:80%s", md.Name, md.Namespace, md.Spec.MetricsPath)
	}
	switch {
	case available == 0 && desired > 0:
		md.Status.Phase = "Pending"
	case available < desired:
		md.Status.Phase = "Progressing"
	default:
		md.Status.Phase = "Available"
	}

	cond := metav1.Condition{
		Type:               "Ready",
		Status:             metav1.ConditionFalse,
		Reason:             "ReplicasUnavailable",
		Message:            fmt.Sprintf("%d/%d serving pods available", available, desired),
		ObservedGeneration: md.Generation,
	}
	if available >= desired {
		cond.Status = metav1.ConditionTrue
		cond.Reason = "AllReplicasAvailable"
	}
	meta.SetStatusCondition(&md.Status.Conditions, cond)

	return r.Status().Update(ctx, md)
}

func selectorLabels(md *mlv1alpha1.ModelDeployment) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":       "model-server",
		"app.kubernetes.io/instance":   md.Name,
		"app.kubernetes.io/managed-by": "model-operator",
	}
}

// SetupWithManager registers the reconciler and declares which objects
// trigger it: the CR itself plus the Deployment/Service it owns, so that
// out-of-band changes to children (e.g. a manual scale) are reverted.
func (r *ModelDeploymentReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&mlv1alpha1.ModelDeployment{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Complete(r)
}
