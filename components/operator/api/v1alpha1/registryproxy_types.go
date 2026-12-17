package v1alpha1

import (
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// RegistryProxySpec defines the desired state of RegistryProxy.
type RegistryProxySpec struct {
	// Details of the default used proxy
	Proxy RegistryProxySpecProxy `json:"proxy,omitempty"`
}

type RegistryProxySpecProxy struct {
	// URL of the Connectivity Proxy, with protocol
	// +kubebuilder:validation:MaxLength=2048
	// +kubebuilder:validation:Pattern=`^https?://[A-Za-z0-9._~%-]+(:[0-9]+)?(/[A-Za-z0-9._~%!$'()*+;:@/-]*)?$`
	URL string `json:"url,omitempty"`

	// Location ID of the connection
	// used to set the SAP-Connectivity-SCC-Location_ID header on every forwarded request
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9._-]*$`
	LocationID string `json:"locationID,omitempty"`
}

type State string
type Served string
type ConditionType string
type ConditionReason string

// TODO: add condition types, reasons, labels

const (
	StateReady      State = "Ready"
	StateProcessing State = "Processing"
	StateWarning    State = "Warning"
	StateError      State = "Error"
	StateDeleting   State = "Deleting"

	ServedTrue  Served = "True"
	ServedFalse Served = "False"

	// installation and deletion details
	ConditionTypeInstalled ConditionType = "Installed"

	// prerequisites and soft dependencies
	ConditionTypeConfigured ConditionType = "Configured"

	// controller deployment failure details
	ConditionTypeDeploymentFailure = ConditionType("DeploymentFailure")

	// deletion
	ConditionTypeDeleted ConditionType = "Deleted"

	// connectivity proxy prerequisite
	ConditionPrerequisitesSatisfied ConditionType = "PrerequisitesSatisfied"

	ConditionReasonConfiguration                ConditionReason = "Configuration"
	ConditionReasonConfigurationErr             ConditionReason = "ConfigurationErr"
	ConditionReasonConfigured                   ConditionReason = "Configured"
	ConditionReasonInstallation                 ConditionReason = "Installation"
	ConditionReasonInstallationErr              ConditionReason = "InstallationErr"
	ConditionReasonInstalled                    ConditionReason = "Installed"
	ConditionReasonDeploymentReplicaFailure     ConditionReason = "DeploymentReplicaFailure"
	ConditionReasonRegistryProxyDuplicated      ConditionReason = "RegistryProxyDuplicated"
	ConditionReasonDeletion                     ConditionReason = "Deletion"
	ConditionReasonDeletionErr                  ConditionReason = "DeletionErr"
	ConditionReasonDeleted                      ConditionReason = "Deleted"
	ConditionReasonConnectivityProxyAvailable   ConditionReason = "ConnectivityProxyAvailable"
	ConditionReasonConnectivityProxyUnavailable ConditionReason = "ConnectivityProxyUnavailable"
	ConditionReasonConnectivityProxySkipped     ConditionReason = "ConnectivityProxySkipped"
	ConditionReasonProxyURLInavlid              ConditionReason = "ProxyURLInvalid"
	ConditionReasonProxyConfigInvalid           ConditionReason = "ProxyConfigInvalid"

	Finalizer = "registry-proxy-operator.kyma-project.io/deletion-hook"
)

// RegistryProxyStatus defines the observed state of RegistryProxy.
type RegistryProxyStatus struct {

	// State signifies current state of RegistryProxy.
	// Value can be one of ("Ready", "Processing", "Error", "Deleting").
	// +kubebuilder:validation:Enum=Processing;Deleting;Ready;Error;Warning
	State State `json:"state,omitempty"`

	// Served signifies that current RegistryProxy is managed.
	// Value can be one of ("True", "False").
	// +kubebuilder:validation:Enum=True;False
	Served Served `json:"served"`

	// TODO: status, or maybe conditions is enough?
	// Conditions associated with CustomStatus.
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="age",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="Installed",type="string",JSONPath=".status.conditions[?(@.type=='Installed')].status"
// +kubebuilder:printcolumn:name="Prerequisites Satisfied",type="string",JSONPath=".status.conditions[?(@.type=='PrerequisitesSatisfied')].status"
// +kubebuilder:printcolumn:name="state",type="string",JSONPath=".status.state"

// RegistryProxy is the Schema for the RegistryProxies API.
type RegistryProxy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata"`

	Spec   RegistryProxySpec   `json:"spec"`
	Status RegistryProxyStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// RegistryProxyList contains a list of RegistryProxy.
type RegistryProxyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata"`
	Items           []RegistryProxy `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(GroupVersion, &RegistryProxy{}, &RegistryProxyList{})
		metav1.AddToGroupVersion(s, GroupVersion)
		return nil
	})
}

// TODO: check if we can use some kind of generic here, alongisde with Conenction CRD
func (rp *RegistryProxy) UpdateCondition(c ConditionType, s metav1.ConditionStatus, r ConditionReason, msg string) {
	condition := metav1.Condition{
		Type:               string(c),
		Status:             s,
		LastTransitionTime: metav1.Now(),
		Reason:             string(r),
		Message:            msg,
	}
	meta.SetStatusCondition(&rp.Status.Conditions, condition)
}

func (rp *RegistryProxy) RemoveCondition(c ConditionType) {
	_ = meta.RemoveStatusCondition(&rp.Status.Conditions, string(c))
}

func (s *RegistryProxy) IsServedEmpty() bool {
	return s.Status.Served == ""
}
