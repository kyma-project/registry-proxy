package charttest

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// chartDir returns the absolute path to the registry-proxy Helm chart,
// resolved relative to this test file so the test is CWD-independent.
func chartDir(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	require.True(t, ok, "could not resolve caller for chart path")
	// components/operator/charttest/render_test.go -> repo root is three up.
	root := filepath.Join(filepath.Dir(thisFile), "..", "..", "..")
	return filepath.Join(root, "config", "registry-proxy")
}

// renderManifests runs `helm template` and returns the raw multi-document YAML.
func renderManifests(t *testing.T, setStringArgs ...string) string {
	t.Helper()
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm binary not found on PATH; skipping chart render test (runs in CI)")
	}
	args := []string{"template", "test", chartDir(t)}
	args = append(args, setStringArgs...)
	cmd := exec.Command("helm", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	require.NoErrorf(t, err, "helm template failed: %s", stderr.String())
	return stdout.String()
}

type k8sObject struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Spec struct {
		Template struct {
			Spec struct {
				Containers []struct {
					Name string `yaml:"name"`
					Env  []struct {
						Name  string `yaml:"name"`
						Value string `yaml:"value"`
					} `yaml:"env"`
				} `yaml:"containers"`
			} `yaml:"spec"`
		} `yaml:"template"`
	} `yaml:"spec"`
}

// managerEnv decodes every rendered document and returns the env list of the
// registry-proxy-controller container in the manager Deployment.
func managerEnv(t *testing.T, manifests string) []struct {
	Name  string `yaml:"name"`
	Value string `yaml:"value"`
} {
	t.Helper()
	dec := yaml.NewDecoder(bytes.NewBufferString(manifests))
	for {
		var obj k8sObject
		if err := dec.Decode(&obj); err != nil {
			break
		}
		if obj.Kind != "Deployment" {
			continue
		}
		for _, c := range obj.Spec.Template.Spec.Containers {
			if c.Name == "registry-proxy-controller" {
				return c.Env
			}
		}
	}
	t.Fatalf("registry-proxy-controller container not found in rendered Deployment")
	return nil
}

func TestManagerTemplateQuotesProxyValues(t *testing.T) {
	// A YAML scalar breakout payload: a double quote closes the hand-written
	// scalar, and the following lines try to inject a sibling env var.
	breakout := "x\"\n            - name: EVIL\n              value: pwn"

	manifests := renderManifests(t,
		"--set", "global.images.connection=img:1",
		"--set-string", "global.proxy.url="+breakout,
	)

	env := managerEnv(t, manifests)

	proxyURLCount := 0
	for _, e := range env {
		require.NotEqual(t, "EVIL", e.Name, "YAML breakout injected a sibling env var")
		if e.Name == "PROXY_URL" {
			proxyURLCount++
			require.Equal(t, breakout, e.Value, "PROXY_URL must carry the payload verbatim, not break out")
		}
	}
	require.Equal(t, 1, proxyURLCount, "expected exactly one PROXY_URL env var")
}

func TestManagerTemplateQuotesLocationID(t *testing.T) {
	// A YAML scalar breakout payload aimed at the PROXY_LOCATION_ID scalar.
	breakout := "loc\"\n            - name: EVIL\n              value: pwn"

	manifests := renderManifests(t,
		"--set", "global.images.connection=img:1",
		"--set", "global.proxy.url=https://ok",
		"--set-string", "global.proxy.locationID="+breakout,
	)

	env := managerEnv(t, manifests)

	locCount := 0
	for _, e := range env {
		require.NotEqual(t, "EVIL", e.Name, "YAML breakout injected a sibling env var via locationID")
		if e.Name == "PROXY_LOCATION_ID" {
			locCount++
			require.Equal(t, breakout, e.Value, "PROXY_LOCATION_ID must carry the payload verbatim, not break out")
		}
	}
	require.Equal(t, 1, locCount, "expected exactly one PROXY_LOCATION_ID env var")
}
