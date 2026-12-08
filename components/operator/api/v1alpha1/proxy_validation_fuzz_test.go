package v1alpha1

import (
	"math/rand"
	"strings"
	"testing"

	"helm.sh/helm/v3/pkg/strvals"
)

// TestProxyValidationInertUnderFuzz asserts that every value ValidateProxyURL
// accepts is strvals-inert: fed into the real strvals.ParseInto exactly as the
// operator's flag builder feeds it (`global.proxy.url=<value>`), it yields the
// single intended nested key with the value verbatim — no sibling keys, no
// extra nesting. This is the property that actually matters for the strvals
// injection vector, and it is checked against the real parser, not re-derived
// from the validator's own reject-list (which would be a tautology). The
// validator may reject anything; what it must never do is accept a value that
// strvals then expands into more than the one intended override.
func TestProxyValidationInertUnderFuzz(t *testing.T) {
	const iterations = 1000
	// Characters mixed into candidate URLs, weighted toward the dangerous ones.
	alphabet := []rune("abcABC0123./-_~%:@" + ",=[]\"{}' \r\n\t" + "https://")
	r := rand.New(rand.NewSource(1))

	accepted := 0
	for i := 0; i < iterations; i++ {
		n := 1 + r.Intn(40)
		var sb strings.Builder
		// Half the candidates start from a plausible URL prefix so some are accepted.
		if r.Intn(2) == 0 {
			sb.WriteString("https://host")
		}
		for j := 0; j < n; j++ {
			sb.WriteRune(alphabet[r.Intn(len(alphabet))])
		}
		candidate := sb.String()

		if err := ValidateProxyURL(candidate); err != nil {
			continue
		}
		accepted++

		// Feed the accepted value through the real strvals parser the same way
		// github.com/kyma-project/manager-toolkit's flag builder does.
		got := map[string]interface{}{}
		if err := strvals.ParseInto("global.proxy.url="+candidate, got); err != nil {
			t.Fatalf("accepted value broke strvals.ParseInto (%q): %v", candidate, err)
		}
		global, ok := got["global"].(map[string]interface{})
		if !ok || len(got) != 1 {
			t.Fatalf("accepted value injected top-level keys: %q -> %#v", candidate, got)
		}
		proxy, ok := global["proxy"].(map[string]interface{})
		if !ok || len(global) != 1 {
			t.Fatalf("accepted value injected sibling keys under global: %q -> %#v", candidate, global)
		}
		if len(proxy) != 1 || proxy["url"] != candidate {
			t.Fatalf("accepted value did not round-trip as a single verbatim url: %q -> %#v", candidate, proxy)
		}
	}
	// Sanity: the corpus must exercise the accept path, or the test proves nothing.
	if accepted == 0 {
		t.Fatal("fuzz corpus accepted zero values; test exercises only the reject path")
	}
	t.Logf("accepted %d/%d candidates, all strvals-inert", accepted, iterations)
}
