package state

import (
	"testing"

	"github.com/kyma-project/registry-proxy/components/registry-proxy/api/v1alpha1"

	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

// connectionWithUID returns the Connection with a stable UID set, so that a
// controller OwnerReference pointing at it can be matched by
// metav1.IsControlledBy in the handlers under test.
func connectionWithUID(c v1alpha1.Connection) v1alpha1.Connection {
	if c.UID == "" {
		c.UID = types.UID("test-connection-uid")
	}
	return c
}

// seedOwnedBy marks obj as controlled by connection (sets the controller
// OwnerReference) so it represents a resource this operator legitimately
// created. Seed objects through this helper whenever a test exercises the
// update path, otherwise the ownership guard will (correctly) refuse to adopt
// them. The connection must already carry a UID (see connectionWithUID).
func seedOwnedBy(t *testing.T, scheme *runtime.Scheme, connection *v1alpha1.Connection, obj client.Object) {
	t.Helper()
	require.NotEmpty(t, connection.UID, "connection needs a UID for ownership to be matchable")
	require.NoError(t, controllerutil.SetControllerReference(connection, obj, scheme))
	// sanity: the guard the handlers use must now accept it
	require.True(t, isControlledByConnection(obj.(metav1.Object), connection))
}
