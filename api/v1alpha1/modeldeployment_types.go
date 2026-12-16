package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ModelDeploymentSpec defines the desired state of a served AI model.
type ModelDeploymentSpec struct {
	// ModelName is the human-readable name of the model being served
	// (e.g. "sentiment-analyzer"). It is propagated to the serving pods
	// as the MODEL_NAME environment variable.
	// +kubebuilder:validation:MinLength=1
	ModelName string `json:"modelName"`

	// Image is the container image that serves the model.
	// +kubebuilder:validation:MinLength=1
	Image string `json:"image"`

	// Replicas is the number of serving pods to run.
	// +kubebuilder:default=1
	// +kubebuilder:validation:Minimum=0
	// +optional
	Replicas *int32 `json:"replicas,omitempty"`

	// Port is the container port the model server listens on.
	// +kubebuilder:default=8080
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	// +optional
	Port int32 `json:"port,omitempty"`

	// Resources are the compute resources for each serving pod. Setting
	// modest defaults matters at the edge, where nodes are small.
	// +optional
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`

	// Args are passed to the container entrypoint. Real model servers
	// such as vLLM are configured entirely through CLI flags
	// (model id, max model length, batching limits).
	// +optional
	Args []string `json:"args,omitempty"`

	// Env adds environment variables to the serving container, after
	// MODEL_NAME. Use it for engine tuning knobs (for example
	// VLLM_CPU_KVCACHE_SPACE) or Hugging Face settings.
	// +optional
	Env []corev1.EnvVar `json:"env,omitempty"`

	// ReadinessProbe gates traffic and the Available phase. Large model
	// servers take minutes to download weights and warm up, so without a
	// probe a pod would be reported ready long before it can serve.
	// +optional
	ReadinessProbe *corev1.Probe `json:"readinessProbe,omitempty"`

	// SharedMemorySize mounts a memory-backed emptyDir at /dev/shm with
	// this size limit. Inference engines that use PyTorch worker
	// processes (vLLM included) need more than the 64Mi container default.
	// +optional
	SharedMemorySize *resource.Quantity `json:"sharedMemorySize,omitempty"`

	// MetricsPath, when set, marks the pods for Prometheus scraping on
	// Port at this path (prometheus.io/* annotations) and is reported in
	// status.metricsEndpoint. vLLM serves metrics at /metrics on its API port.
	// +optional
	MetricsPath string `json:"metricsPath,omitempty"`
}

// ModelDeploymentStatus defines the observed state of a ModelDeployment.
type ModelDeploymentStatus struct {
	// AvailableReplicas is the number of serving pods that are ready.
	AvailableReplicas int32 `json:"availableReplicas"`

	// Phase is a coarse summary of the deployment state:
	// Pending, Progressing, or Available.
	Phase string `json:"phase,omitempty"`

	// MetricsEndpoint is the in-cluster URL of the Prometheus metrics
	// endpoint, set when spec.metricsPath is configured.
	// +optional
	MetricsEndpoint string `json:"metricsEndpoint,omitempty"`

	// Conditions represent the latest available observations of the
	// ModelDeployment's state.
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=mdep
// +kubebuilder:printcolumn:name="Model",type=string,JSONPath=`.spec.modelName`
// +kubebuilder:printcolumn:name="Desired",type=integer,JSONPath=`.spec.replicas`
// +kubebuilder:printcolumn:name="Available",type=integer,JSONPath=`.status.availableReplicas`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// ModelDeployment is the Schema for the modeldeployments API.
type ModelDeployment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ModelDeploymentSpec   `json:"spec,omitempty"`
	Status ModelDeploymentStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ModelDeploymentList contains a list of ModelDeployment.
type ModelDeploymentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ModelDeployment `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ModelDeployment{}, &ModelDeploymentList{})
}
