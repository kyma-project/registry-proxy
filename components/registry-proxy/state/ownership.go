package state

import (
	"github.com/kyma-project/registry-proxy/components/registry-proxy/api/v1alpha1"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// isControlledByConnection reports whether obj carries a controller
// OwnerReference pointing at the given Connection (matched by UID).
//
// The reconciler fetches the Deployment, Service, and PeerAuthentication by a
// name/namespace derived from the Connection name. Without this check it would
// adopt and overwrite any pre-existing same-name object it did not create,
// regardless of who owns it (CWE-862, improper resource adoption). Handlers
// must call this before mutating a fetched object and refuse to touch one that
// is not controlled by the Connection.
func isControlledByConnection(obj metav1.Object, connection *v1alpha1.Connection) bool {
	return metav1.IsControlledBy(obj, connection)
}
