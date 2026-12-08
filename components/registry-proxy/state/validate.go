package state

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"slices"

	"github.com/kyma-project/registry-proxy/components/registry-proxy/api/v1alpha1"
	"github.com/kyma-project/registry-proxy/components/registry-proxy/fsm"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
)

func sFnValidateReverseProxyURL(_ context.Context, m *fsm.StateMachine) (fsm.StateFn, *ctrl.Result, error) {
	// An empty proxy.url is a valid configuration: the reverse-proxy upstream is
	// then taken from the Connectivity Proxy CR (see sFnConnectivityProxyURL).
	// Only validate when the user actually set the field.
	if rawURL := m.State.Connection.Spec.Proxy.URL; rawURL != "" {
		if err := validateReverseProxyURL(rawURL); err != nil {
			m.State.Connection.UpdateCondition(
				v1alpha1.ConditionConnectionReady,
				metav1.ConditionFalse,
				v1alpha1.ConditionReasonInvalidProxyURL,
				fmt.Sprintf("Invalid Connectivity Proxy URL: %s", err.Error()))
			return stop()
		}
	}
	return nextState(sFnConnectivityProxyURL)
}

// validateReverseProxyURL checks that a user-supplied proxy URL is a well-formed
// absolute http(s) URL and that it does not point at a sensitive host (cloud
// metadata, link-local, loopback, or unspecified addresses). The parsed URL is
// forwarded verbatim to httputil.NewSingleHostReverseProxy and dialed with the
// tenant's credential attached, so an unvalidated value is an SSRF / credential
// redirection sink.
//
// Host names are intentionally not resolved: the legitimate value is a
// cluster-internal DNS name (e.g. connectivity-proxy.kyma-system.svc.cluster.local),
// and resolving arbitrary names here would both break that case and introduce a
// TOCTOU gap between validation and the proxy pod's own dial. The guard therefore
// rejects dangerous IP literals; DNS-based egress remains governed by the module's
// network posture.
func validateReverseProxyURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return err
	}

	if !parsed.IsAbs() {
		return fmt.Errorf("URL %q must be absolute and include a scheme", rawURL)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("unsupported URL scheme %q: only http and https are allowed", parsed.Scheme)
	}

	host := parsed.Hostname()
	if host == "" {
		return fmt.Errorf("URL %q must include a host", rawURL)
	}

	if ip := net.ParseIP(host); ip != nil && isDeniedIP(ip) {
		return fmt.Errorf("URL host %q is not allowed (loopback, link-local, metadata, or unspecified address)", host)
	}

	return nil
}

// metadataIPs are well-known cloud instance-metadata endpoints. The IPv4 one is
// already covered by the link-local check; the IPv6 one is a unique-local address
// and must be listed explicitly (blocking the whole fd00::/8 ULA range would also
// reject legitimate cluster-internal addresses).
var metadataIPs = []net.IP{
	net.ParseIP("169.254.169.254"),
	net.ParseIP("fd00:ec2::254"),
}

// isDeniedIP reports whether an IP literal must never be used as the reverse-proxy
// upstream: loopback, link-local (which covers the 169.254.169.254 cloud metadata
// endpoint), unspecified addresses, or a known cloud metadata endpoint.
func isDeniedIP(ip net.IP) bool {
	if ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() {
		return true
	}
	return slices.ContainsFunc(metadataIPs, ip.Equal)
}
