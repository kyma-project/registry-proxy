# Design: Sanitize RegistryProxy `proxy.url` and `proxy.locationID` before the privileged Helm install

Issue: kyma-project/registry-proxy#200
Date: 2026-12-02
Base: `publicUpstream/main` @ e55e6da
Branch: `fix/200-sanitize-proxy-url`

## Intent and why

`RegistryProxy.spec.proxy.url` and `spec.proxy.locationID` are user-settable CR
fields that flow, unsanitized, into the operator's privileged Helm install.
A user who can create or edit a RegistryProxy CR can inject attacker-controlled
Helm overrides and arbitrary Deployment YAML that the operator then applies under
its cluster-privileged service account. This is a privilege-escalation / RCE
vector, not a cosmetic validation gap.

The fix closes it at every layer the value passes through: admission (CRD schema),
reconcile-time validation (Go), the flag-building path (strvals), and chart
rendering (template quoting). Defense in depth, because any single layer can be
bypassed (e.g. raw apiserver write skipping a webhook, or a future caller of the
flag builder).

## Confirmed exploit (verified on base commit)

Both sinks are real and reachable on current `main`:

1. **strvals override injection.**
   `apply.go:updateProxy` → `flags.WithProxyURL` / `WithProxyLocationID`
   (`components/operator/flags/flags.go:31-39`) set `global.proxy.url` /
   `global.proxy.locationID`. The builder's `Build()`
   (`manager-toolkit/installation/chart/flags.go:29`) does
   `fmt.Sprintf("%s=%v", key, value)` then `strvals.ParseInto`. A value such as
   `v,global.images.connection=ATTACKER_IMG` injects a sibling dotted-path override,
   swapping the connection image the operator installs.

2. **YAML scalar breakout.**
   `config/registry-proxy/templates/manager/manager.yaml:47,51` render
   `value: "{{ .Values.global.proxy.url }}"` — a hand-written double-quoted scalar
   with no `quote`/`toYaml`. A `"`+newline payload breaks out of the scalar and
   injects arbitrary YAML into the rendered manager Deployment.

Validation that should stop this is toothless: `validate.go:17` does
`_, err := url.Parse(...)` and discards the result; `url.Parse` accepts almost any
string, including the payloads above. `locationID` is not validated at all.

Leftover debug line `fmt.Printf("trouble: %s\n", proxy.URL)` at `apply.go:75`.

## Goals

- A RegistryProxy CR cannot inject Helm overrides or Deployment YAML through
  `proxy.url` / `proxy.locationID`.
- Bad values are rejected at `kubectl apply` (CRD schema) AND fail the reconcile
  with a clear status condition if they somehow reach the controller.
- `proxy.url` is a well-formed absolute `http(s)` URL; `proxy.locationID` matches a
  conservative allowlist.
- Full test + eval coverage proving the specific issue payloads are rejected and
  cannot break chart rendering.

## Known limitations (accepted trade-offs)

The allowlist is deliberately narrow — it rejects some syntactically-valid URLs
that are not expected for a Connectivity Proxy endpoint. These are accepted, not
bugs:

- **Query strings are rejected.** `=` is excluded, so `https://proxy/path?token=x`
  fails validation. A proxy base URL used as `PROXY_URL` does not legitimately carry
  a query, and allowing `=` would reopen the strvals vector at the CRD layer. The URL
  pattern's path class does not include `?` or `&` either — admitting them while
  banning `=` would advertise query support that is impossible to use.
- **Userinfo in the authority is rejected.** `https://user:pass@host` fails because
  `@` appears only in the path char class, not before the host. A Connectivity Proxy
  URL does not carry in-URL basic-auth credentials.
- **IPv6 literal hosts are rejected.** `[` is a strvals metacharacter in the
  reject-list and the host char class has no brackets, so `https://[2001:db8::1]:8443`
  fails. Connectivity Proxy endpoints in Kyma are in-cluster DNS names
  (`connectivity-proxy.kyma-system.svc.cluster.local`) or hostnames; an IPv6 literal
  is not an expected value. Use the DNS name. If an IPv6 literal is ever required,
  widen the host portion of the pattern to allow a bracketed group and drop `[`/`]`
  from the reject-list only inside that group.
- **Scheme must be lowercase.** `^https?` is case-sensitive, so `HTTPS://...` is
  rejected even though RFC 3986 schemes are case-insensitive. Harmless; use lowercase.

## Non-goals

- No change to the legitimate behavior: a valid `proxy.url` still skips the
  Connectivity Proxy readiness check; an empty one still uses the in-cluster proxy.
- No change to the `components/registry-proxy` Connection CRD (separate component,
  separate flow — its proxy values go to structured env vars, not strvals/Helm).
- Not rearchitecting the manager-toolkit flag builder to avoid strvals globally;
  we harden the values we feed it. (Noted as a follow-up below.)

## Anti-goals

- Do not merely add the CRD pattern and call it done — the discarded `url.Parse`
  and the unquoted template must also be fixed, or the defense is single-layer.
- Do not reject legitimate location IDs by over-tightening the allowlist.

## Constraints

- `GOTOOLCHAIN=go1.24.6` for `make lint` (local toolchain skew).
- CRD YAML is generated by `controller-gen` via `make manifests`; schema changes go
  on the Go struct as kubebuilder markers, never hand-edited into the YAML.
- Existing tests use testify, table-driven, in-package (`package state`,
  `package flags`).
- `global.proxy.url`/`locationID` already round-trip through `flags_test.go` — extend
  that test rather than duplicate the harness.

## Approaches considered

**A. Defense in depth across all four layers (chosen).** CRD schema markers +
meaningful runtime validation + reject strvals metacharacters before the flag
builder + quote the chart template. Covers every sink the issue names and the
intent behind each. Largest change, but it's the correct-by-construction fix and
each layer is independently cheap.

**B. CRD schema only.** Add `Pattern`/`MaxLength`, regenerate. Cheapest. Rejected:
single layer. A raw apiserver write that bypasses the schema (or a weaker pattern)
still reaches the privileged install; the discarded `url.Parse` and unquoted
template stay as latent footguns for any future caller.

**C. Runtime validation only.** Fix `validate.go`, skip CRD markers. Rejected: the
bad CR is still accepted by the apiserver and sits in an Error state instead of
being rejected at apply time (worse UX), and there's no `maxLength` bound at the
schema.

Chosen: **A**. B and C are each a strict subset of A, and the issue's own proposed
fix asks for all four layers.

## The how (decided)

### 1. CRD schema validation — `components/operator/api/v1alpha1/registryproxy_types.go`

On `RegistryProxySpecProxy`:

```go
type RegistryProxySpecProxy struct {
	// URL of the Connectivity Proxy, with protocol
	// +kubebuilder:validation:MaxLength=2048
	// +kubebuilder:validation:Pattern=`^https?://[A-Za-z0-9._~%-]+(:[0-9]+)?(/[A-Za-z0-9._~%!$&'()*+;:@/?&-]*)?$`
	URL string `json:"url,omitempty"`

	// Location ID of the connection
	// used to set the SAP-Connectivity-SCC-Location_ID header on every forwarded request
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9._-]*$`
	LocationID string `json:"locationID,omitempty"`
}
```

- URL pattern: absolute `http`/`https`, host, optional port, optional path/query.
  The path/query char class deliberately **excludes** `, = [ "` and space, so the
  CRD pattern is itself a strvals/YAML metacharacter gate — not merely a shape check.
  Verified under Go RE2 against the issue payloads and path-smuggled variants
  (`https://h/,global.images.connection=X` is rejected). `maxLength 2048`.
  Note: because `=` is excluded, a URL carrying a real query like `?foo=bar` is
  rejected. This is intentional — a Connectivity Proxy base URL used as the
  `PROXY_URL` env of an HTTP forward proxy does not legitimately carry a query
  string, and allowing `=` would reopen the strvals vector at the CRD layer. Bare
  query keys (`?a`) still pass.
- LocationID: conservative allowlist `[A-Za-z0-9._-]` (user decision), `maxLength 253`.
  Empty allowed (`*`) since the field is optional. Excludes `, = [ "` and CR/LF — the
  strvals and header-injection metacharacters.

**Layer model (important):** the CRD `Pattern` is the primary allowlist and, with the
tightened char class above, blocks all known metacharacters on its own. The Go
raw-string reject-list (steps 2 and 3) is a **denylist backstop** for callers that
bypass the CRD (raw apiserver write, future internal caller) — it is not the primary
gate and is not required to be exhaustive of every YAML-active character. The chart
`quote` (step 4) is the final backstop at render time.

Regenerate both CRD artifacts with `make -C components/operator manifests`
(writes `config/operator-autogenerated/crd/...` and
`config/operator/templates/crd/...`). Commit the regenerated YAML.

### 2. Meaningful runtime validation — `components/operator/state/validate.go`

Replace the discarded `url.Parse` with a real check, and validate LocationID:

- `url.ParseRequestURI(spec.Proxy.URL)`; require `IsAbs()`, scheme in
  {`http`,`https`}, non-empty `Host`; reject if the raw string contains any of
  `\r \n , = [ "` (strvals/YAML metacharacters) regardless of what the parser
  tolerates.
- Validate `spec.Proxy.LocationID` against the same allowlist regexp as the CRD
  (`^[A-Za-z0-9._-]*$`), compiled once at package level.
- On failure set `ConditionPrerequisitesSatisfied=False` with the existing
  `ConditionReasonProxyURLInavlid` and `stop()`. (Reason const name keeps its
  current spelling to avoid an unrelated rename; message text is clear.)

Validation stays in `sFnValidateConnectivityProxyCRD`, which already gates the
`proxy.url != ""` fast path before `sFnApplyResources`.

### 3. Reject metacharacters before the flag builder — `components/operator/state/apply.go` / `flags.go`

Layer-2 guard independent of CRD. Change `updateProxy` to return an error:

```go
func updateProxy(fb *flags.Builder, proxy v1alpha1.RegistryProxySpecProxy) error
```

It returns an error if either value contains a strvals/YAML metacharacter
(`\r \n , = [ "`). In `sFnApplyResources`, call it right after the label/istio
flags and, on error, mirror the existing `Build()` failure path exactly
(`apply.go:38-50`): set `State=Error`, `UpdateCondition(ConditionTypeInstalled,
False, ConditionReasonInstallationErr, err)`, then `stopWithEventualError(err)`.
Remove the `fmt.Printf("trouble: %s\n", proxy.URL)` debug line (`apply.go:75`).

With runtime validation (step 2) and the tightened CRD pattern (step 1) in place
this is belt-and-suspenders — a denylist backstop, not the primary gate — but it
protects the flag builder from any future caller that doesn't pre-validate.

### 4. Quote the chart template — `config/registry-proxy/templates/manager/manager.yaml`

```yaml
            - name: PROXY_URL
              value: {{ .Values.global.proxy.url | quote }}
            ...
            - name: PROXY_LOCATION_ID
              value: {{ .Values.global.proxy.locationID | quote }}
```

`quote` escapes embedded quotes/newlines, making scalar breakout impossible even if
a value reaches the template. Lines 45/49 `{{- if }}` guards stay.

### 5. Remove debug line

Delete `apply.go:75` `fmt.Printf("trouble: %s\n", proxy.URL)`.

## Tests and evals (same commit)

**Gate tests (deterministic, local, free):**

- `validate_test.go`: table of URLs — valid (`https://proxy:8443/x`), and the issue
  payloads: `v,global.images.connection=ATTACKER_IMG`, `x"\n- name: EVIL`, scheme-less
  `proxy.example`, `ftp://...`, CR/LF-bearing strings. Assert rejected → `False` /
  `ProxyURLInvalid` / `stop()`; valid → proceeds to `sFnApplyResources`. Table for
  LocationID: valid `eu-central-1`, rejected `a,b`, `a=b`, `a"b`, `a\nb`.
- `apply_test.go` / `flags_test.go`: assert `updateProxy` with a metacharacter value
  errors and never reaches `Build()`; extend the existing round-trip test to prove a
  clean value still produces the expected nested map.
- **Helm render test** (new, `config`-level Go test or a `helm template` invocation in
  CI): render `manager.yaml` with `global.proxy.url` set to the quote+newline payload;
  assert the parsed Deployment has exactly one `PROXY_URL` env var and no injected
  keys/containers. Proves the `quote` fix. Uses `helm template`; skipped with a clear
  message if the `helm` binary is absent locally, always run in CI.

**Eval (proof the fix generalizes):** a fuzz-style table feeding random
metacharacter-bearing strings through `validate` + `Build()` + `helm template`,
asserting none produce extra Helm keys or extra rendered env vars. Pass threshold:
100% rejected-or-inert.

## What's left to the builder

- The URL regexp is verified under Go RE2. controller-gen compiles the same string
  into the CRD `pattern` (validated by the apiserver as ECMA262/RE2-compatible). The
  pattern uses only features common to both (anchors, char classes, `?`/`*`/`+`
  quantifiers, grouping) — no lookaround or backrefs — so one shared string literal
  works for both the kubebuilder marker and the Go `regexp.MustCompile`. Keep it as a
  single exported constant and reference it from both `validate.go` and (as the marker
  literal) the struct. If a future reader needs the LocationID pattern in Go too, same
  constant approach.
- Whether to also validate on the `components/registry-proxy` Connection CRD is out
  of scope here (different sink, structured env vars) — noted as a possible follow-up,
  not done in this PR.

## Follow-up (not this PR)

The manager-toolkit `flagsBuilder.Build()` `fmt.Sprintf("%s=%v")`+`strvals.ParseInto`
pattern is a latent injection footgun for *every* caller, not just proxy fields.
Worth a separate upstream issue proposing a structural value path (`map`→Helm values
directly, no strvals round-trip). Out of scope for #200.

## Communication

PR only, referencing #200 (user decision). No separate issue comment. PR description
states the confirmed exploit, the layers fixed, and the follow-up.
