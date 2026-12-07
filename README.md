# provider-healthchecks

`provider-healthchecks` lets you manage [Healthchecks.io](https://healthchecks.io) checks — the cron
job and heartbeat monitors that alert you when a job stops pinging — as Kubernetes resources. It is
for people who already run [Crossplane](https://crossplane.io/), a Kubernetes add-on that keeps
external systems in line with resources you declare, and who want their checks configured from Git
instead of by hand in the Healthchecks web interface.

It is a native Crossplane *provider*, the plug-in that teaches Crossplane one external system. It
talks to the [Healthchecks Management API v3](https://healthchecks.io/docs/api/) directly, and works
with the hosted healthchecks.io service and with a self-hosted Healthchecks.

## Install

You need a Kubernetes cluster with Crossplane v2 installed. Apply
[`examples/install.yaml`](examples/install.yaml), with the tag changed to a
[released version](https://github.com/devantler-tech/provider-healthchecks/releases):

```sh
kubectl apply -f examples/install.yaml
kubectl get providers.pkg.crossplane.io provider-healthchecks
```

The provider is ready when the second command shows `INSTALLED` and `HEALTHY` as `True`. Installing
it only adds resource types to the cluster; nothing reaches Healthchecks until you configure
credentials and create a resource.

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

## Configure

Healthchecks API keys belong to one project. Create a **read-write** key in the project's settings
(*Settings › API Access*) and put it in a `Secret` as one JSON value:

```json
{"apiKey": "...", "baseURL": "https://healthchecks.io"}
```

`baseURL` is optional and defaults to `https://healthchecks.io`; set it to the address of a
self-hosted Healthchecks. A read-only key is refused with a clear error: Healthchecks hides a check's
UUID, ping URL and integrations from it, so nothing can be managed with one. The key is sent only in
the `X-Api-Key` header, never logged and never put in an error.

The `baseURL` must use `https`, because the provider sends the API key there. Plain `http` is
accepted only for a host that looks like a Service inside the cluster: one with no dots
(`healthchecks`), or one that ends in `.svc` or `.svc.cluster.local`
(`healthchecks.monitoring.svc.cluster.local`). An IP address needs `https`. This is a check of the
name only, so over `http` the key crosses the cluster network in clear: use `https` unless you trust
that network.

Then point a provider config at it. Start from
[`examples/providerconfig/`](examples/providerconfig/). One provider config reaches one project; to
manage checks in several projects, create one provider config per project.

**Whoever may create these resources acts with that project's API key.** A `Check` whose external
name is another check's UUID adopts that check, and deleting the resource deletes it. So prefer one
namespace for all checks of a project, with its own `ProviderConfig`:

1. Fill in the `Secret` in `providerconfig.yaml` and apply it to that namespace, with its
   `ProviderConfig`. Keep the filled-in file out of Git. The `ProviderConfig` reads only a `Secret`
   in its own namespace.
2. Set `spec.providerConfigRef: {kind: ProviderConfig, name: healthchecks}` on every `Check`.
3. Use Kubernetes RBAC so that only the people and controllers who should manage checks may create
   `Check`s, and only in that namespace.

A `ClusterProviderConfig` named `default` (`secret.yaml` and `clusterproviderconfig.yaml`) is used by
every resource that sets no `spec.providerConfigRef`. Use it only where everyone who may create a
`Check` in any namespace may also manage every check of the project.

## Create a check

`Check` is namespaced, in the API group `healthchecks.m.crossplane.io/v1alpha1`. Start from
[`examples/check.yaml`](examples/check.yaml):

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
    timeout: 300
    grace: 300
    channels:
      - Ops email
      - On-call phone
  writeConnectionSecretToRef:
    name: prod-heartbeat-ping
```

`spec.forProvider` takes these fields, all optional:

| Field | Healthchecks field | Notes |
|---|---|---|
| `name`, `slug`, `description` | `name`, `slug`, `desc` | `slug` is lowercase letters, digits, `_` and `-` |
| `tags` | `tags` | a list; compared as a set |
| `timeout` | `timeout` | seconds, 60 to 31536000; makes a simple check |
| `schedule`, `timezone` | `schedule`, `tz` | cron or OnCalendar; makes a cron check; `timezone` only with `schedule` |
| `grace` | `grace` | seconds, 60 to 31536000 |
| `manualResume`, `methods` | `manual_resume`, `methods` | `methods` is `""` or `"POST"` |
| `channels` | `channels` | integrations, by id or exact name; compared as a set |
| `startKeywords`, `successKeywords`, `failureKeywords` | `start_kw`, `success_kw`, `failure_kw` | lists; compared as sets |
| `filterSubject`, `filterBody`, `filterHTTPBody`, `filterDefaultFail` | `filter_*` | booleans |

`status.atProvider` shows the check's UUID, `status` (`new`, `up`, `grace`, `down` or `paused`),
`started`, `lastPing`, `nextPing`, `nPings`, its integrations as ids, and the current value of every
field above.

Things to know:

- **The ping URL is in the connection secret.** The provider writes the check's ping URL to the
  `Secret` named by `writeConnectionSecretToRef`, under the key `pingURL`, for the job that pings it.
  It is never put in `status`: anyone who knows the URL can ping the check, and `status` is readable
  by everyone who can read the resource.
- **Adopting an existing check.** Set the `crossplane.io/external-name` annotation to the check's
  UUID (it is the last part of its ping URL) before the first reconcile, and the provider adopts the
  check instead of creating one. Slugs are not unique in Healthchecks, so a check is never adopted by
  its slug. Without the annotation the provider creates a check and records the UUID Healthchecks
  gives it.
- **A failed create can leave a check behind.** Healthchecks chooses a check's UUID, so if the
  create request fails after Healthchecks saved the check (a timeout, for example), the retry creates
  a second check. Delete the extra check in Healthchecks if that happens.
- **Unset fields are filled in.** A field left out of `forProvider` is not managed. When the
  management policies include `LateInitialize` (the default `*` does), the provider copies the
  check's current value into the spec, and from then on keeps it. A list set to `[]` is managed as
  empty: `channels: []` keeps the check without integrations.
- **Integrations by name.** Each `channels` entry is an integration's id or its exact,
  case-sensitive name. The provider looks the names up in the project before it compares or sends
  them, and stops with an error if a name matches no integration or more than one (two integrations
  can share a name; refer to those by id). Nothing is sent while a name does not resolve, so a typo
  never creates a check. Renaming an integration in Healthchecks breaks a reference by name until
  the spec is changed. To notify every integration, list them; the API's `*` is not supported.
- **Integrations themselves are not managed.** The Healthchecks API can list integrations but not
  create or change them, so create them in the web interface and refer to them from your checks.
- **A timeout or a schedule.** A check is either simple (`timeout`) or cron (`schedule`, with an
  optional `timezone`); the API server refuses a spec with both. Setting `schedule` turns a simple
  check into a cron check. Setting `timeout` on a cron check turns it back into a simple one: the
  provider sends the timeout without a schedule. The API documentation does not describe that
  switch; it is what Healthchecks' own code does (`hc/api/views.py`, where a timeout without a
  schedule makes the check simple). If a self-hosted Healthchecks behaves differently, the `Check`
  stays out of sync and keeps retrying; switch the check by hand in that case.
- **Use canonical time zone names.** Healthchecks renames some zones it accepts, such as
  `Europe/Kiev` to `Europe/Kyiv`. A spec with the old name never matches the check and is updated on
  every poll.

## Rate limits

Healthchecks allows about 100 API requests a minute and answers more with HTTP 429, which the
provider treats as an error to retry later with a backoff, never as a missing check. Observing a
check costs one request, or two when its `channels` are set and not empty. The provider polls each
check every 5 minutes by default, so 50 checks cost about 20 requests a minute. For many more checks,
raise `--poll`, or lower `--max-reconcile-rate` (10 a second by default) to spread out the burst
when the provider starts.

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

## License

Apache-2.0, see [`LICENSE`](LICENSE).
