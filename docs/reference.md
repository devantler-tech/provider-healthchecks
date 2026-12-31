# Reference

How `provider-healthchecks` behaves in detail. To install it and create a first check, start with the
[README](../README.md).

## The address of the API

The `baseURL` must use `https`, because the provider sends the API key there. Plain `http` is
accepted only for `localhost` and for a host that looks like a Service inside the cluster: one that
ends in `.svc` or `.svc.cluster.local` (`healthchecks.monitoring.svc.cluster.local`). A name with no
dots is refused, because the resolver also tries it with the node's search domains, which can lead
outside the cluster. An IP address needs `https`. This is a check of the name only, so over `http`
the key crosses the cluster network in clear: use `https` unless you trust that network.

## The fields of a check

`spec.forProvider` takes these fields, all optional:

| Field                                                                | Healthchecks field                     | Notes                                                                   |
|----------------------------------------------------------------------|----------------------------------------|-------------------------------------------------------------------------|
| `name`, `slug`, `description`                                        | `name`, `slug`, `desc`                 | `slug` is lowercase letters, digits, `_` and `-`                        |
| `tags`                                                               | `tags`                                 | a list; compared as a set                                               |
| `timeout`                                                            | `timeout`                              | seconds, 60 to 31536000; makes a simple check                           |
| `schedule`, `timezone`                                               | `schedule`, `tz`                       | cron or OnCalendar; makes a cron check; `timezone` only with `schedule` |
| `grace`                                                              | `grace`                                | seconds, 60 to 31536000                                                 |
| `manualResume`, `methods`                                            | `manual_resume`, `methods`             | `methods` is `""` or `"POST"`                                           |
| `channels`                                                           | `channels`                             | integrations, by id or exact name; compared as a set                    |
| `startKeywords`, `successKeywords`, `failureKeywords`                | `start_kw`, `success_kw`, `failure_kw` | lists; compared as sets                                                 |
| `filterSubject`, `filterBody`, `filterHTTPBody`, `filterDefaultFail` | `filter_*`                             | booleans                                                                |

`status.atProvider` shows the check's UUID, `status` (`new`, `up`, `grace`, `down` or `paused`),
`started`, `lastPing`, `nextPing`, `nPings`, its integrations as ids, and the current value of every
field above. When Healthchecks provides a public status badge URL, it appears in
`status.atProvider.badgeUrl`.

`Ready` tells you whether the provider found the check. A monitor can be down and still exist.
If Healthchecks reports the check missing, `Ready` becomes false even under
`managementPolicies: [Observe]`. It becomes true again when the provider finds the check.

## Things to know

- **The ping URL is in the connection secret.** The provider writes the check's ping URL to the
  `Secret` named by `writeConnectionSecretToRef`, under the key `pingURL`, for the job that pings it.
  It is not in `status`, but that does not keep the check secret from readers of the resource: the
  UUID at the end of the URL is the check's external name. Limit who may read `Check`s.
- **Adopting an existing check.** Set the `crossplane.io/external-name` annotation to the check's
  UUID (it is the last part of its ping URL) before the first reconcile, and the provider adopts the
  check instead of creating one. A `Check` with a `slug` also adopts the project's check with that
  slug: the provider asks Healthchecks to find it before creating one, and Healthchecks updates and
  returns it. Slugs are not unique in Healthchecks; if several checks share one, Healthchecks picks
  one of them. Otherwise the provider creates a check and records the UUID Healthchecks gives it.
- **Without a slug, a failed create can leave a check behind.** Healthchecks chooses a check's UUID,
  so if the create request fails after Healthchecks saved the check (a timeout, for example), the
  retry creates a second check. With a slug, the retry finds the first check instead. Set a slug, or
  delete the extra check in Healthchecks if that happens.
- **Unset fields are filled in.** A field left out of `forProvider` is not managed. When the
  management policies include `LateInitialize` (the default `*` does), the provider copies the
  check's current value into the spec, and from then on keeps it. A list set to `[]` is managed as
  empty: `startKeywords: []` keeps the check without start keywords. Four fields are never filled
  in: `timeout`, `schedule` and `timezone`, so that a spec can still switch between a simple and a
  cron check, and `channels`, so that the spec never keeps the id of an integration someone deletes
  in Healthchecks.
- **Tags on imported checks.** Healthchecks separates tags at ordinary spaces. A tab inside
  a tag stays part of that tag. The spec disallows whitespace inside a tag, so if any tag
  contains it, the provider shows the complete list in status and leaves an omitted `tags`
  field unset. Set `tags` explicitly to replace that list.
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
- **Legacy time zone names.** Healthchecks stores some zones it accepts under their current name,
  such as `Europe/Kiev` as `Europe/Kyiv`. The provider compares a legacy name in the spec as the
  current one, using the table of Healthchecks' own `hc/lib/tz.py`. A self-hosted Healthchecks that
  renames a zone not in that table keeps the `Check` updating on every poll; use the current name.

## Rate limits

Healthchecks allows about 100 API requests a minute and answers more with HTTP 429, which the
provider treats as an error to retry later with a backoff, never as a missing check. Observing a
check costs one request, or two when its `channels` are set and not empty. The provider polls each
check every 5 minutes by default, so 50 checks cost about 20 requests a minute. For many more checks,
raise `--poll`, or lower `--max-reconcile-rate` (10 a second by default) to spread out the burst
when the provider starts.
