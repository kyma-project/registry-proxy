package state

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kyma-project/registry-proxy/components/registry-proxy/api/v1alpha1"
	"github.com/kyma-project/registry-proxy/components/registry-proxy/fsm"
	"github.com/kyma-project/registry-proxy/components/registry-proxy/resources"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func Test_sFnHandleService(t *testing.T) {
	t.Run("when service does not exist on kubernetes should create service and apply it", func(t *testing.T) {
		someService := corev1.Service{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "serversome-service",
				Namespace: "wherever",
			},
		}
		scheme := minimalScheme(t)
		updateWasCalled := false
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(&someService).WithInterceptorFuncs(interceptor.Funcs{
			Update: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				updateWasCalled = true
				return nil
			},
		}).Build()

		m := fsm.StateMachine{
			State: fsm.SystemState{
				Connection: v1alpha1.Connection{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "connection",
						Namespace: "maslo",
					},
					Spec: v1alpha1.ConnectionSpec{
						Proxy: v1alpha1.ConnectionSpecProxy{
							URL: "http://test-proxy-url",
						},
						Target: v1alpha1.ConnectionSpecTarget{
							Host: "dummy",
						},
					},
				},
			},
			Log:    zap.NewNop().Sugar(),
			Client: fakeClient,
			Scheme: scheme,
		}
		next, result, err := sFnHandleService(context.Background(), &m)
		require.Nil(t, err)
		require.NotNil(t, result)
		require.Equal(t, ctrl.Result{RequeueAfter: time.Minute}, *result)
		require.Nil(t, next)
		require.False(t, updateWasCalled)
	})

	t.Run("when cannot get service from kubernetes should stop processing", func(t *testing.T) {
		scheme := minimalScheme(t)
		createOrUpdateWasCalled := false
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, client client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				return errors.New("typical error message")
			},
			Create: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				createOrUpdateWasCalled = true
				return nil
			},
			Update: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				createOrUpdateWasCalled = true
				return nil
			},
		}).Build()

		m := fsm.StateMachine{
			State: fsm.SystemState{
				Connection: v1alpha1.Connection{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "connection",
						Namespace: "maslo",
					},
					Spec: v1alpha1.ConnectionSpec{
						Proxy: v1alpha1.ConnectionSpecProxy{
							URL: "http://test-proxy-url",
						},
						Target: v1alpha1.ConnectionSpecTarget{
							Host: "dummy",
						},
					},
				},
			},
			Log:    zap.NewNop().Sugar(),
			Client: fakeClient,
			Scheme: scheme,
		}
		next, result, err := sFnHandleService(context.Background(), &m)
		require.NotNil(t, err)
		require.ErrorContains(t, err, "typical error message")
		require.Nil(t, result)
		require.Nil(t, next)
		require.False(t, createOrUpdateWasCalled)
	})

	t.Run("when service does not exist on kubernetes and create fails should stop processing", func(t *testing.T) {
		scheme := minimalScheme(t)
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				return errors.New("funny error message")
			},
		}).Build()

		m := fsm.StateMachine{
			State: fsm.SystemState{
				Connection: v1alpha1.Connection{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "connection",
						Namespace: "maslo",
					},
					Spec: v1alpha1.ConnectionSpec{
						Proxy: v1alpha1.ConnectionSpecProxy{
							URL: "http://test-proxy-url",
						},
						Target: v1alpha1.ConnectionSpecTarget{
							Host: "dummy",
						},
					},
				},
			},
			Log:    zap.NewNop().Sugar(),
			Client: fakeClient,
			Scheme: scheme,
		}
		next, result, err := sFnHandleService(context.Background(), &m)
		require.NotNil(t, err)
		require.ErrorContains(t, err, "funny error message")
		require.Nil(t, result)
		require.Nil(t, next)
	})

	t.Run("when deployment exists on kubernetes, no changes in Service needed, and NodePort is empty, requeue", func(t *testing.T) {
		connection := connectionWithUID(v1alpha1.Connection{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "connection",
				Namespace: "maslo",
			},
			Spec: v1alpha1.ConnectionSpec{
				Proxy: v1alpha1.ConnectionSpecProxy{
					URL: "http://test-proxy-url",
				},
				Target: v1alpha1.ConnectionSpecTarget{
					Host: "dummy",
				},
			},
		})
		service := resources.NewService(&connection)
		scheme := minimalScheme(t)
		seedOwnedBy(t, scheme, &connection, service)
		createOrUpdateWasCalled := false
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(service).WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				createOrUpdateWasCalled = true
				return nil
			},
			Update: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				createOrUpdateWasCalled = true
				return nil
			},
		}).Build()

		m := fsm.StateMachine{
			State: fsm.SystemState{
				Connection: connection,
			},
			Log:    zap.NewNop().Sugar(),
			Client: fakeClient,
			Scheme: scheme,
		}
		next, result, err := sFnHandleService(context.Background(), &m)
		require.Nil(t, err)
		require.NotNil(t, result)
		require.Equal(t, ctrl.Result{RequeueAfter: time.Minute}, *result)
		require.Nil(t, next)
		require.False(t, createOrUpdateWasCalled)
		require.Empty(t, m.State.Connection.Status.Conditions)
		require.NotNil(t, m.State.Service)
	})
	t.Run("when deployment exists on kubernetes, no changes in Service needed, and NodePort is ready, update RP status", func(t *testing.T) {
		connection := connectionWithUID(v1alpha1.Connection{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "connection",
				Namespace: "maslo",
			},
			Spec: v1alpha1.ConnectionSpec{
				Proxy: v1alpha1.ConnectionSpecProxy{
					URL: "http://test-proxy-url",
				},
				Target: v1alpha1.ConnectionSpecTarget{
					Host: "dummy",
				},
			},
		})
		service := resources.NewService(&connection)
		service.Spec.Ports[0].NodePort = 1234
		scheme := minimalScheme(t)
		seedOwnedBy(t, scheme, &connection, service)
		createOrUpdateWasCalled := false
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(service).WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				createOrUpdateWasCalled = true
				return nil
			},
			Update: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				createOrUpdateWasCalled = true
				return nil
			},
		}).Build()

		m := fsm.StateMachine{
			State: fsm.SystemState{
				Connection: connection,
			},
			Log:    zap.NewNop().Sugar(),
			Client: fakeClient,
			Scheme: scheme,
		}
		next, result, err := sFnHandleService(context.Background(), &m)
		require.Nil(t, err)
		require.Nil(t, result)
		require.NotNil(t, next)
		requireEqualFunc(t, sFnHandleDeployment, next)
		require.False(t, createOrUpdateWasCalled)
		require.Empty(t, m.State.Connection.Status.Conditions)
		require.NotNil(t, m.State.Service)
		require.Equal(t, int32(1234), m.State.NodePort)
	})
	t.Run("when service exists on kubernetes and we need changes should update it requeue", func(t *testing.T) {
		connection := connectionWithUID(v1alpha1.Connection{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "connection",
				Namespace: "maslo",
			},
			Spec: v1alpha1.ConnectionSpec{
				Proxy: v1alpha1.ConnectionSpecProxy{
					URL: "http://test-proxy-url",
				},
				Target: v1alpha1.ConnectionSpecTarget{
					Host: "dummy",
				},
			},
		})
		service := resources.NewService(&connection)
		service.Spec.Type = corev1.ServiceTypeClusterIP
		scheme := minimalScheme(t)
		seedOwnedBy(t, scheme, &connection, service)
		createWasCalled := false
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(service).WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				createWasCalled = true
				return nil
			},
		}).Build()

		m := fsm.StateMachine{
			State: fsm.SystemState{
				Connection: connection,
			},
			Log:    zap.NewNop().Sugar(),
			Client: fakeClient,
			Scheme: scheme,
		}
		next, result, err := sFnHandleService(context.Background(), &m)
		require.Nil(t, err)
		require.NotNil(t, result)
		require.Equal(t, ctrl.Result{RequeueAfter: time.Minute}, *result)
		require.Nil(t, next)
		require.False(t, createWasCalled)
		updatedService := &corev1.Service{}
		getErr := fakeClient.Get(context.Background(), client.ObjectKey{
			Name:      "connection",
			Namespace: "maslo",
		}, updatedService)
		require.NoError(t, getErr)
		require.Equal(t, updatedService.Spec.Type, corev1.ServiceTypeNodePort)
	})

	t.Run("when deployment exists on kubernetes and update fails should stop processing", func(t *testing.T) {
		connection := connectionWithUID(v1alpha1.Connection{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "connection",
				Namespace: "maslo",
			},
			Spec: v1alpha1.ConnectionSpec{
				Proxy: v1alpha1.ConnectionSpecProxy{
					URL: "http://test-proxy-url",
				},
				Target: v1alpha1.ConnectionSpecTarget{
					Host: "dummy",
				},
			},
		})
		service := resources.NewService(&connection)
		service.Spec.Type = corev1.ServiceTypeClusterIP
		scheme := minimalScheme(t)
		seedOwnedBy(t, scheme, &connection, service)
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(service).WithInterceptorFuncs(interceptor.Funcs{
			Update: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				return errors.New("sad error message")
			},
		}).Build()

		m := fsm.StateMachine{
			State: fsm.SystemState{
				Connection: connection,
			},
			Log:    zap.NewNop().Sugar(),
			Client: fakeClient,
			Scheme: scheme,
		}
		next, result, err := sFnHandleService(context.Background(), &m)
		require.NotNil(t, err)
		require.ErrorContains(t, err, "sad error message")
		require.Nil(t, result)
		require.Nil(t, next)
	})
	t.Run("when a same-name Service exists but is not owned by the Connection should refuse to adopt it", func(t *testing.T) {
		connection := connectionWithUID(v1alpha1.Connection{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "connection",
				Namespace: "maslo",
			},
			Spec: v1alpha1.ConnectionSpec{
				Proxy:  v1alpha1.ConnectionSpecProxy{URL: "http://test-proxy-url"},
				Target: v1alpha1.ConnectionSpecTarget{Host: "dummy"},
			},
		})
		// A pre-existing unrelated ClusterIP Service with the same name, NOT
		// owned by this Connection. The guard must not flip it to NodePort.
		foreign := &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "connection",
				Namespace: "maslo",
			},
			Spec: corev1.ServiceSpec{
				Type: corev1.ServiceTypeClusterIP,
				Ports: []corev1.ServicePort{
					{Name: "existing", Port: 9999},
				},
			},
		}
		scheme := minimalScheme(t)
		updateWasCalled := false
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(foreign).WithInterceptorFuncs(interceptor.Funcs{
			Update: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				updateWasCalled = true
				return nil
			},
		}).Build()

		m := fsm.StateMachine{
			State: fsm.SystemState{
				Connection: connection,
			},
			Log:    zap.NewNop().Sugar(),
			Client: fakeClient,
			Scheme: scheme,
		}

		next, result, err := sFnHandleService(context.Background(), &m)

		require.Error(t, err)
		require.ErrorContains(t, err, "not owned by this Connection")
		require.Nil(t, result)
		require.Nil(t, next)
		require.False(t, updateWasCalled, "must not overwrite an unowned Service")

		// the foreign Service must remain untouched (still ClusterIP)
		unchanged := &corev1.Service{}
		require.NoError(t, fakeClient.Get(context.Background(),
			client.ObjectKey{Name: "connection", Namespace: "maslo"}, unchanged))
		require.Equal(t, corev1.ServiceTypeClusterIP, unchanged.Spec.Type)

		requireContainsCondition(t, m.State.Connection.Status,
			v1alpha1.ConditionConnectionDeployed,
			metav1.ConditionFalse,
			v1alpha1.ConditionReasonError,
			"service maslo/connection already exists and is not owned by this Connection")
	})
}
