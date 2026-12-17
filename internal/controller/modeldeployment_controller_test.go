package controller

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	mlv1alpha1 "github.com/VikaasVenkatesh/model-operator/api/v1alpha1"
)

func newTestReconciler(t *testing.T, objs ...runtime.Object) *ModelDeploymentReconciler {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := mlv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(objs...).
		WithStatusSubresource(&mlv1alpha1.ModelDeployment{}).
		Build()
	return &ModelDeploymentReconciler{Client: c, Scheme: scheme}
}

func TestReconcileCreatesDeploymentAndService(t *testing.T) {
	replicas := int32(2)
	md := &mlv1alpha1.ModelDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "sentiment", Namespace: "default"},
		Spec: mlv1alpha1.ModelDeploymentSpec{
			ModelName: "sentiment-analyzer",
			Image:     "toy-model-server:0.1.0",
			Replicas:  &replicas,
			Port:      8080,
		},
	}
	r := newTestReconciler(t, md)
	ctx := context.Background()
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: "sentiment", Namespace: "default"}}

	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}

	var deploy appsv1.Deployment
	if err := r.Get(ctx, req.NamespacedName, &deploy); err != nil {
		t.Fatalf("expected Deployment to be created: %v", err)
	}
	if got := *deploy.Spec.Replicas; got != 2 {
		t.Errorf("replicas = %d, want 2", got)
	}
	container := deploy.Spec.Template.Spec.Containers[0]
	if container.Image != "toy-model-server:0.1.0" {
		t.Errorf("image = %q", container.Image)
	}
	if container.Env[0].Name != "MODEL_NAME" || container.Env[0].Value != "sentiment-analyzer" {
		t.Errorf("MODEL_NAME env not propagated, got %+v", container.Env)
	}
	if len(deploy.OwnerReferences) != 1 || deploy.OwnerReferences[0].Kind != "ModelDeployment" {
		t.Errorf("Deployment not owned by ModelDeployment: %+v", deploy.OwnerReferences)
	}

	var svc corev1.Service
	if err := r.Get(ctx, req.NamespacedName, &svc); err != nil {
		t.Fatalf("expected Service to be created: %v", err)
	}
	if got := svc.Spec.Ports[0].TargetPort.IntValue(); got != 8080 {
		t.Errorf("service targetPort = %d, want 8080", got)
	}
}

func TestReconcileRevertsManualScale(t *testing.T) {
	replicas := int32(2)
	md := &mlv1alpha1.ModelDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "sentiment", Namespace: "default"},
		Spec: mlv1alpha1.ModelDeploymentSpec{
			ModelName: "sentiment-analyzer",
			Image:     "toy-model-server:0.1.0",
			Replicas:  &replicas,
			Port:      8080,
		},
	}
	r := newTestReconciler(t, md)
	ctx := context.Background()
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: "sentiment", Namespace: "default"}}

	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatalf("initial Reconcile: %v", err)
	}

	// Simulate someone scaling the child Deployment out-of-band.
	var deploy appsv1.Deployment
	if err := r.Get(ctx, req.NamespacedName, &deploy); err != nil {
		t.Fatal(err)
	}
	five := int32(5)
	deploy.Spec.Replicas = &five
	if err := r.Update(ctx, &deploy); err != nil {
		t.Fatal(err)
	}

	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatalf("second Reconcile: %v", err)
	}
	if err := r.Get(ctx, req.NamespacedName, &deploy); err != nil {
		t.Fatal(err)
	}
	if got := *deploy.Spec.Replicas; got != 2 {
		t.Errorf("replicas after drift = %d, want 2 (drift should be reverted)", got)
	}
}

func TestReconcileStatusPhase(t *testing.T) {
	md := &mlv1alpha1.ModelDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "m", Namespace: "default"},
		Spec: mlv1alpha1.ModelDeploymentSpec{
			ModelName: "m",
			Image:     "img:1",
			Port:      8080,
		},
	}
	r := newTestReconciler(t, md)
	ctx := context.Background()
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: "m", Namespace: "default"}}

	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}

	var got mlv1alpha1.ModelDeployment
	if err := r.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	// Fake client never runs pods, so availability stays 0 for desired 1.
	if got.Status.Phase != "Pending" {
		t.Errorf("phase = %q, want Pending", got.Status.Phase)
	}
	if len(got.Status.Conditions) != 1 || got.Status.Conditions[0].Type != "Ready" {
		t.Errorf("expected a Ready condition, got %+v", got.Status.Conditions)
	}
}

func TestReconcileVLLMStyleSpec(t *testing.T) {
	shm := resource.MustParse("2Gi")
	md := &mlv1alpha1.ModelDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "qwen", Namespace: "default"},
		Spec: mlv1alpha1.ModelDeploymentSpec{
			ModelName: "qwen2.5-0.5b",
			Image:     "vllm/vllm-openai-cpu:v0.35.0",
			Port:      8000,
			Args:      []string{"Qwen/Qwen2.5-0.5B-Instruct", "--max-model-len", "2048"},
			Env:       []corev1.EnvVar{{Name: "VLLM_CPU_KVCACHE_SPACE", Value: "2"}},
			ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{
				HTTPGet: &corev1.HTTPGetAction{Path: "/health", Port: intstr.FromInt32(8000)},
			}},
			SharedMemorySize: &shm,
			MetricsPath:      "/metrics",
		},
	}
	r := newTestReconciler(t, md)
	ctx := context.Background()
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: "qwen", Namespace: "default"}}
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}

	var deploy appsv1.Deployment
	if err := r.Get(ctx, req.NamespacedName, &deploy); err != nil {
		t.Fatal(err)
	}
	pod := deploy.Spec.Template
	c := pod.Spec.Containers[0]
	if len(c.Args) != 3 || c.Args[0] != "Qwen/Qwen2.5-0.5B-Instruct" {
		t.Errorf("args not propagated: %v", c.Args)
	}
	if len(c.Env) != 2 || c.Env[0].Name != "MODEL_NAME" || c.Env[1].Name != "VLLM_CPU_KVCACHE_SPACE" {
		t.Errorf("env = %+v, want MODEL_NAME then user env", c.Env)
	}
	if c.ReadinessProbe == nil || c.ReadinessProbe.HTTPGet.Path != "/health" {
		t.Errorf("readiness probe not propagated: %+v", c.ReadinessProbe)
	}
	if len(pod.Spec.Volumes) != 1 || pod.Spec.Volumes[0].EmptyDir.Medium != corev1.StorageMediumMemory {
		t.Errorf("expected memory-backed /dev/shm volume, got %+v", pod.Spec.Volumes)
	}
	if len(c.VolumeMounts) != 1 || c.VolumeMounts[0].MountPath != "/dev/shm" {
		t.Errorf("expected /dev/shm mount, got %+v", c.VolumeMounts)
	}
	if pod.Annotations["prometheus.io/path"] != "/metrics" || pod.Annotations["prometheus.io/port"] != "8000" {
		t.Errorf("scrape annotations = %v", pod.Annotations)
	}

	var got mlv1alpha1.ModelDeployment
	if err := r.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	if want := "http://qwen.default.svc:80/metrics"; got.Status.MetricsEndpoint != want {
		t.Errorf("metricsEndpoint = %q, want %q", got.Status.MetricsEndpoint, want)
	}
}
