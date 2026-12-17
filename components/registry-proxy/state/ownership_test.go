package state

import (
	"testing"

	"github.com/kyma-project/registry-proxy/components/registry-proxy/api/v1alpha1"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

func TestIsControlledByConnection(t *testing.T) {
	connection := &v1alpha1.Connection{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "connection",
			Namespace: "maslo",
			UID:       types.UID("conn-uid"),
		},
	}

	t.Run("true when object has a controller owner ref to the connection", func(t *testing.T) {
		obj := &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "connection",
				Namespace: "maslo",
				OwnerReferences: []metav1.OwnerReference{
					{
						APIVersion: v1alpha1.GroupVersion.String(),
						Kind:       "Connection",
						Name:       "connection",
						UID:        types.UID("conn-uid"),
						Controller: boolPtr(true),
					},
				},
			},
		}
		require.True(t, isControlledByConnection(obj, connection))
	})

	t.Run("false when object has no owner references", func(t *testing.T) {
		obj := &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: "connection", Namespace: "maslo"},
		}
		require.False(t, isControlledByConnection(obj, connection))
	})

	t.Run("false when owner ref has a different UID (same-name collision)", func(t *testing.T) {
		obj := &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "connection",
				Namespace: "maslo",
				OwnerReferences: []metav1.OwnerReference{
					{
						APIVersion: v1alpha1.GroupVersion.String(),
						Kind:       "Connection",
						Name:       "connection",
						UID:        types.UID("someone-else"),
						Controller: boolPtr(true),
					},
				},
			},
		}
		require.False(t, isControlledByConnection(obj, connection))
	})

	t.Run("false when owner ref is not the controller", func(t *testing.T) {
		obj := &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "connection",
				Namespace: "maslo",
				OwnerReferences: []metav1.OwnerReference{
					{
						APIVersion: v1alpha1.GroupVersion.String(),
						Kind:       "Connection",
						Name:       "connection",
						UID:        types.UID("conn-uid"),
						Controller: boolPtr(false),
					},
				},
			},
		}
		require.False(t, isControlledByConnection(obj, connection))
	})
}

func boolPtr(b bool) *bool { return &b }
