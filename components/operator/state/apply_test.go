package state

import (
	"context"
	"testing"

	"github.com/kyma-project/registry-proxy/components/common/cache"
	"github.com/kyma-project/registry-proxy/components/operator/flags"
	"github.com/kyma-project/registry-proxy/components/operator/fsm"
	"go.uber.org/zap"

	"github.com/kyma-project/manager-toolkit/installation/chart"
	"github.com/kyma-project/registry-proxy/components/operator/api/v1alpha1"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

func Test_updateProxy(t *testing.T) {
	t.Run("rejects strvals injection in proxy URL before building flags", func(t *testing.T) {
		fb := flags.NewBuilder()

		err := updateProxy(fb, v1alpha1.RegistryProxySpecProxy{URL: "v,global.images.connection=ATTACKER_IMG"})

		require.Error(t, err)
		built, buildErr := fb.Build()
		require.NoError(t, buildErr)
		require.NotContains(t, built, "global", "no proxy flag should have been set")
	})

	t.Run("rejects metacharacter in locationID before building flags", func(t *testing.T) {
		fb := flags.NewBuilder()

		err := updateProxy(fb, v1alpha1.RegistryProxySpecProxy{URL: "https://valid.com", LocationID: "a,b"})

		require.Error(t, err)
	})

	t.Run("accepts clean values and sets proxy flags", func(t *testing.T) {
		fb := flags.NewBuilder()

		err := updateProxy(fb, v1alpha1.RegistryProxySpecProxy{URL: "https://valid-proxy.com:8443", LocationID: "eu-central-1"})

		require.NoError(t, err)
		built, buildErr := fb.Build()
		require.NoError(t, buildErr)
		global := built["global"].(map[string]interface{})
		proxy := global["proxy"].(map[string]interface{})
		require.Equal(t, "https://valid-proxy.com:8443", proxy["url"])
		require.Equal(t, "eu-central-1", proxy["locationID"])
	})
}

func Test_buildSFnApplyResources(t *testing.T) {
	t.Run("switch state and add condition when condition is missing", func(t *testing.T) {
		m := &fsm.StateMachine{
			State: fsm.SystemState{
				RegistryProxy: v1alpha1.RegistryProxy{},
				ChartConfig: &chart.Config{
					Cache: fixEmptyManifestCache(),
					CacheKey: types.NamespacedName{
						Name:      testInstalledRegistryProxy.GetName(),
						Namespace: testInstalledRegistryProxy.GetNamespace(),
					},
					Release: chart.Release{
						Name:      testInstalledRegistryProxy.GetName(),
						Namespace: testInstalledRegistryProxy.GetNamespace(),
					},
				},
				FlagsBuilder: flags.NewBuilder(),
			},
			Log:            zap.NewNop().Sugar(),
			IstioReadiness: cache.NewInMemoryBoolCache(),
		}

		next, result, err := sFnApplyResources(context.Background(), m)
		require.Nil(t, err)
		require.Nil(t, result)
		requireEqualFunc(t, sFnVerifyResources, next)

		status := m.State.RegistryProxy.Status
		require.Equal(t, v1alpha1.StateProcessing, status.State)
		requireContainsCondition(t, status,
			v1alpha1.ConditionTypeInstalled,
			metav1.ConditionUnknown,
			v1alpha1.ConditionReasonInstallation,
			"Installing for configuration",
		)
	})

	t.Run("apply resources", func(t *testing.T) {
		m := &fsm.StateMachine{
			State: fsm.SystemState{
				RegistryProxy: *testInstalledRegistryProxy.DeepCopy(),
				ChartConfig: &chart.Config{
					Cache: fixEmptyManifestCache(),
					CacheKey: types.NamespacedName{
						Name:      testInstalledRegistryProxy.GetName(),
						Namespace: testInstalledRegistryProxy.GetNamespace(),
					},
					Release: chart.Release{
						Name:      testInstalledRegistryProxy.GetName(),
						Namespace: testInstalledRegistryProxy.GetNamespace(),
					},
				},
				FlagsBuilder: flags.NewBuilder(),
			},
			Log:            zap.NewNop().Sugar(),
			IstioReadiness: cache.NewInMemoryBoolCache(),
		}

		// run installation process and return verificating state
		next, result, err := sFnApplyResources(context.Background(), m)
		require.Nil(t, err)
		require.Nil(t, result)
		requireEqualFunc(t, sFnVerifyResources, next)
	})

	t.Run("install chart error", func(t *testing.T) {
		m := &fsm.StateMachine{
			State: fsm.SystemState{
				RegistryProxy: *testInstalledRegistryProxy.DeepCopy(),
				ChartConfig: &chart.Config{
					Cache: fixManifestCache("\t"),
					CacheKey: types.NamespacedName{
						Name:      testInstalledRegistryProxy.GetName(),
						Namespace: testInstalledRegistryProxy.GetNamespace(),
					},
				},
				FlagsBuilder: flags.NewBuilder(),
			},
			Log:            zap.NewNop().Sugar(),
			IstioReadiness: cache.NewInMemoryBoolCache(),
		}

		// handle error and return update condition state
		next, result, err := sFnApplyResources(context.Background(), m)
		require.EqualError(t, err, "could not parse chart manifest: yaml: found character that cannot start any token")
		require.Nil(t, result)
		require.Nil(t, next)

		status := m.State.RegistryProxy.Status
		require.Equal(t, v1alpha1.StateError, status.State)
		requireContainsCondition(t, status,
			v1alpha1.ConditionTypeInstalled,
			metav1.ConditionFalse,
			v1alpha1.ConditionReasonInstallationErr,
			"could not parse chart manifest: yaml: found character that cannot start any token",
		)
	})
}
