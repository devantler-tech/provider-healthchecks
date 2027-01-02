# provider-healthchecks

`provider-healthchecks` lets you manage [Healthchecks.io](https://healthchecks.io) checks — the cron
job and heartbeat monitors that alert you when a job stops pinging — as Kubernetes resources. It is
for people who already run [Crossplane](https://crossplane.io/), a Kubernetes add-on that keeps
external systems in line with resources you declare, and who want their checks configured from Git
instead of by hand in the Healthchecks web interface.

It is a native Crossplane *provider*, the plug-in that teaches Crossplane one external system. It
talks to the [Healthchecks Management API v3](https://healthchecks.io/docs/api/) directly, and works
with the hosted healthchecks.io service and with a self-hosted Healthchecks.

This creates a check that notifies you when a job has not pinged it for ten minutes:

```yaml
apiVersion: healthchecks.m.crossplane.io/v1alpha1
kind: Check
metadata:
  name: prod-heartbeat
  namespace: default
spec:
  forProvider:
    name: Production heartbeat
    slug: prod-heartbeat
    timeout: 300 # seconds between pings
    grace: 300 # seconds to wait before alerting
    channels:
      - Ops email # the exact name of an integration in Healthchecks
  # The provider writes the ping URL to this Secret.
  writeConnectionSecretToRef:
    name: prod-heartbeat-ping
```

The [reference](docs/reference.md#the-fields-of-a-check) lists every field.

## Install

Browse published package versions on the [Upbound Marketplace](https://marketplace.upbound.io/providers/devantler-tech/provider-healthchecks).

You need a Kubernetes cluster with Crossplane v2 installed. Apply
[`examples/install.yaml`](examples/install.yaml), which names a recent
[release](https://github.com/devantler-tech/provider-healthchecks/releases):

```sh
kubectl apply -f https://raw.githubusercontent.com/devantler-tech/provider-healthchecks/main/examples/install.yaml
kubectl get providers.pkg.crossplane.io provider-healthchecks
```

The provider is ready when the second command shows `INSTALLED` and `HEALTHY` as `True`. Installing
it only adds resource types to the cluster; nothing reaches Healthchecks until you configure
credentials and create a resource. To verify the package before installing, use the
[signed-package steps below](#verify-the-package-before-installing).

Crossplane turns on a provider's resource types only when a `ManagedResourceActivationPolicy`
activates them. The default policy that Crossplane installs activates every type. If your Crossplane
installation disables or replaces that default, the Healthchecks `ManagedResourceDefinition`s stay
inactive and their kinds cannot be created. Apply a policy that activates them:

```yaml
apiVersion: apiextensions.crossplane.io/v1alpha1
kind: ManagedResourceActivationPolicy
metadata:
  name: provider-healthchecks
spec:
  activate:
    - "*.healthchecks.m.crossplane.io"
```

### Verify the package before installing

Download the install file and use [Cosign](https://docs.sigstore.dev/cosign/system_config/installation/)
3 to verify the version it declares against this repository's release workflow:

```sh
curl -fsSLo install.yaml https://raw.githubusercontent.com/devantler-tech/provider-healthchecks/main/examples/install.yaml
package=$(awk '
  $1 == "package:" &&
  $2 ~ "^ghcr[.]io/devantler-tech/provider-healthchecks:v[0-9]+[.][0-9]+[.][0-9]+$" {print $2}
' install.yaml)
version=${package##*:}
test -n "$version" && cosign verify \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity "https://github.com/devantler-tech/provider-healthchecks/.github/workflows/publish-provider-package.yml@refs/tags/$version" \
  "$package"
```

After verification succeeds, take `docker-manifest-digest` from Cosign's output. In `install.yaml`,
replace `:<version>` at the end of `spec.package` with `@<digest>`, then run
`kubectl apply -f install.yaml`. This installs the exact package you verified.

## Configure

Healthchecks API keys belong to one project. Create a **read-write** key in the project's settings
(*Settings › API Access*) and put it in a `Secret` as one JSON value:

```json
{"apiKey": "...", "baseURL": "https://healthchecks.io"}
```

`baseURL` is optional and defaults to `https://healthchecks.io`. Set it to the address of a
self-hosted Healthchecks only in the credentials of a `ClusterProviderConfig`: a namespaced
`ProviderConfig` with another `baseURL` is refused, so that whoever can write a `Secret` in a
namespace cannot make the provider send requests to any address it can reach. A read-only key is
refused with a clear error: Healthchecks hides a check's UUID, ping URL and integrations from it, so
nothing can be managed with one. The key is sent only in the `X-Api-Key` header, never logged and
never put in an error.

The `baseURL` must use `https`, because the provider sends the API key there. The
[reference](docs/reference.md#the-address-of-the-api) names the exceptions for `http`.

Then point a provider config at it. Start from
[`examples/providerconfig/`](examples/providerconfig/). One provider config reaches one project; to
manage checks in several projects, create one provider config per project.

**Whoever may create these resources acts with that project's API key.** A `Check` whose external
name is another check's UUID, or whose slug is another check's slug, adopts that check, and deleting
the resource deletes it. **Whoever may read them can ping the checks:** a check's UUID, which is its
external name, is enough to ping it. The provider leaves it out of its Events and logs. So prefer one
namespace for all checks of a project, with its own `ProviderConfig`:

1. Fill in the `Secret` in `providerconfig.yaml` and apply it to that namespace, with its
   `ProviderConfig`. Keep the filled-in file out of Git. The `ProviderConfig` reads only a `Secret`
   in its own namespace.
2. Set `spec.providerConfigRef: {kind: ProviderConfig, name: healthchecks}` on every `Check`.
3. Use Kubernetes RBAC so that only the people and controllers who should manage checks may create
   `Check`s, and only in that namespace, and only those who may ping them may read them.

A `ClusterProviderConfig` named `default` (`secret.yaml` and `clusterproviderconfig.yaml`) is used by
every resource that sets no `spec.providerConfigRef`. Use it only where everyone who may create a
`Check` in any namespace may also manage every check of the project.

## Create a check

`Check` is namespaced, in the API group `healthchecks.m.crossplane.io/v1alpha1`. Start from
[`examples/check.yaml`](examples/check.yaml), and know these four things first:

- **Set a `slug`.** The provider then finds an existing check with that slug and adopts it. Without one,
  a create request that fails halfway can leave a second check behind.
- **The ping URL is in the connection secret,** under the key `pingURL`, for the job that pings it.
- **Refer to integrations by exact name or by id.** Create them in the Healthchecks web interface first;
  the API cannot. If a name matches none or several, the provider sends nothing and reports an error.
- **Use either `timeout` or `schedule`:** a heartbeat every so many seconds, or a cron schedule.

The [reference](docs/reference.md) has [every field](docs/reference.md#the-fields-of-a-check), how unset
fields and existing checks are [handled](docs/reference.md#things-to-know), and the
[rate limits](docs/reference.md#rate-limits) to mind with many checks.

### Send the first heartbeat

After the provider writes `prod-heartbeat-ping`, add this to your job's container. Run the job in the
same namespace as the `Check` (`default` in the example).

```yaml
env:
  - name: HEALTHCHECKS_PING_URL
    valueFrom:
      secretKeyRef:
        name: prod-heartbeat-ping
        key: pingURL
```

In a container that already has `curl`, run your job command before sending the ping. Replace
`./run-job` with that command. If it fails, `&&` skips the ping. The shell disables tracing and
`curl` discards its output to keep the URL out of the logs.

```sh
set +x
./run-job && curl -q -fs --max-time 10 -o /dev/null -- "$HEALTHCHECKS_PING_URL"
```

Confirm receipt by looking for a new timestamp after the provider's next poll. This prints only
`status.atProvider.lastPing`.

```sh
kubectl -n default get checks.healthchecks.m.crossplane.io prod-heartbeat \
  -o jsonpath='{.status.atProvider.lastPing}{"\n"}'
```

### Preview an existing check

Download [`examples/check-observe.yaml`](examples/check-observe.yaml) as `check-observe.yaml`.
It uses the `healthchecks` ProviderConfig in `default`. Use the ProviderConfig for the
project that already has the check. Replace the fictional external-name UUID with the
check's UUID from Healthchecks. Keep the filled file out of Git and restrict access to
the Kubernetes resource because the UUID can be used to ping the check.

If a Crossplane `Check` already points to that UUID, use that resource instead of applying
a second one. With `managementPolicies: [Observe]`, Crossplane reads the existing check
and leaves its settings and heartbeat history alone.

```sh
kubectl apply -f check-observe.yaml
kubectl -n default get checks.healthchecks.m.crossplane.io heartbeat-preview \
  -o 'jsonpath=Ready={.status.conditions[?(@.type=="Ready")].status}{"\n"}Healthchecks status={.status.atProvider.status}{"\n"}'
```

`Ready=True` means the provider found the check. The Healthchecks status reports whether
it is `new`, `up`, `grace`, `down` or `paused`. When the condition is blank, wait for the first
reconciliation. If it is false and the check is missing, verify the UUID and the selected
ProviderConfig. The Observe policy leaves a missing check absent.

## Deleting

Deleting a `Check` deletes the check in Healthchecks, with its ping history. Integrations are not
affected.

To stop managing a check without deleting it, leave `Delete` out of `spec.managementPolicies`, for
example `[Observe, Create, Update, LateInitialize]`. With `[Observe]` alone the provider only reports
the check's state in `status.atProvider` and never changes it.

## Contribute

Build and test with `make` (see [`AGENTS.md`](AGENTS.md) for the layout and the checks a change must
pass). The generated files under `apis/v1alpha1/zz_generated.*` and `package/crds/` come from
`make generate`; never edit them by hand.

## Report a bug

Open an [issue](https://github.com/devantler-tech/provider-healthchecks/issues). Report a security
vulnerability privately through
[Report a vulnerability](https://github.com/devantler-tech/provider-healthchecks/security/advisories/new)
instead.

[Devantler Tech](https://devantler.tech/about/) maintains this provider. For help connecting
Healthchecks to your systems, see [integration services](https://devantler.tech/integrations/).

## License

Apache-2.0, see [`LICENSE`](LICENSE).
