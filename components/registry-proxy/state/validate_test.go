package state

import (
	"context"
	"testing"

	"github.com/kyma-project/registry-proxy/components/registry-proxy/api/v1alpha1"
	"github.com/kyma-project/registry-proxy/components/registry-proxy/fsm"

	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func Test_sFnValidateReverseProxyURL(t *testing.T) {
	t.Run("when url is valid should go to the next state", func(t *testing.T) {
		m := fsm.StateMachine{
			State: fsm.SystemState{
				Connection: v1alpha1.Connection{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "connection",
						Namespace: "maslo",
					},
					Spec: v1alpha1.ConnectionSpec{
						Proxy: v1alpha1.ConnectionSpecProxy{
							URL: "http://connectivity-proxy.kyma-system.svc.cluster.local:20003",
						},
					},
				},
			},
		}

		next, result, err := sFnValidateReverseProxyURL(context.Background(), &m)

		// Assert
		// no errors
		require.Nil(t, err)
		// without stopping processing
		require.Nil(t, result)
		// with expected next state
		require.NotNil(t, next)
		requireEqualFunc(t, sFnConnectivityProxyURL, next)
		// function conditions remain unchanged
		require.Empty(t, m.State.Connection.Status.Conditions)
	})

	t.Run("when url is empty should go to the next state (upstream falls back to Connectivity Proxy CR)", func(t *testing.T) {
		m := fsm.StateMachine{
			State: fsm.SystemState{
				Connection: v1alpha1.Connection{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "connection",
						Namespace: "maslo",
					},
					Spec: v1alpha1.ConnectionSpec{
						Proxy: v1alpha1.ConnectionSpecProxy{
							URL: "",
						},
					},
				},
			},
		}

		next, result, err := sFnValidateReverseProxyURL(context.Background(), &m)

		require.Nil(t, err)
		require.Nil(t, result)
		require.NotNil(t, next)
		requireEqualFunc(t, sFnConnectivityProxyURL, next)
		require.Empty(t, m.State.Connection.Status.Conditions)
	})

	t.Run("when url is invalid should stop processing", func(t *testing.T) {
		testCases := map[string]struct {
			url             string
			expectedMessage string
		}{
			"malformed url": {
				url:             ":thisURLisbroken",
				expectedMessage: "Invalid Connectivity Proxy URL: parse \":thisURLisbroken\": missing protocol scheme",
			},
			"relative url without scheme": {
				url:             "connectivity-proxy.kyma-system.svc.cluster.local",
				expectedMessage: "Invalid Connectivity Proxy URL: URL \"connectivity-proxy.kyma-system.svc.cluster.local\" must be absolute and include a scheme",
			},
			"unsupported scheme": {
				url:             "file:///etc/passwd",
				expectedMessage: "Invalid Connectivity Proxy URL: unsupported URL scheme \"file\": only http and https are allowed",
			},
			"cloud metadata endpoint (ipv4)": {
				url:             "http://169.254.169.254",
				expectedMessage: "Invalid Connectivity Proxy URL: URL host \"169.254.169.254\" is not allowed (loopback, link-local, metadata, or unspecified address)",
			},
			"cloud metadata endpoint (ipv6)": {
				url:             "http://[fd00:ec2::254]",
				expectedMessage: "Invalid Connectivity Proxy URL: URL host \"fd00:ec2::254\" is not allowed (loopback, link-local, metadata, or unspecified address)",
			},
			"loopback": {
				url:             "http://127.0.0.1:8080",
				expectedMessage: "Invalid Connectivity Proxy URL: URL host \"127.0.0.1\" is not allowed (loopback, link-local, metadata, or unspecified address)",
			},
			"unspecified": {
				url:             "http://0.0.0.0",
				expectedMessage: "Invalid Connectivity Proxy URL: URL host \"0.0.0.0\" is not allowed (loopback, link-local, metadata, or unspecified address)",
			},
		}

		for name, tc := range testCases {
			t.Run(name, func(t *testing.T) {
				m := fsm.StateMachine{
					State: fsm.SystemState{
						Connection: v1alpha1.Connection{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "connection",
								Namespace: "maslo",
							},
							Spec: v1alpha1.ConnectionSpec{
								Proxy: v1alpha1.ConnectionSpecProxy{
									URL: tc.url,
								},
							},
						},
					},
				}

				next, result, err := sFnValidateReverseProxyURL(context.Background(), &m)

				// Assert
				// no errors
				require.Nil(t, err)
				// without stopping processing
				require.Nil(t, result)
				// with expected next state
				require.Nil(t, next)
				// function has proper condition
				requireContainsCondition(t, m.State.Connection.Status,
					v1alpha1.ConditionConnectionReady,
					metav1.ConditionFalse,
					v1alpha1.ConditionReasonInvalidProxyURL,
					tc.expectedMessage)
			})
		}
	})
}
