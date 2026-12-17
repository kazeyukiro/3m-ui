# REALITY target selection

This package supplies the reviewed candidate catalog and the on-node scanner used
by the panel to propose a REALITY target (`reality-config.dest`). Passing a probe
is a compatibility check, not a guarantee against fallback abuse.

## Reviewed catalog

`candidates.json` replaces the old unreviewed 100-host text list. There is no
quota on target count. Each entry records its sources, rationale, service kind,
`auto_select` decision, review time and vantage point, hosting observations,
known risks, decision explanation, and the last probe's evidence.

The reviewed catalog contains **14 entries, 6 enabled**:

| Host | Automatic selection | Review basis |
| --- | --- | --- |
| www.libreoffice.org | Yes | Project homepage inspected; repeated local probes passed |
| www.debian.org | Yes | Project homepage inspected; displayed ISO download uses cdimage.debian.org; repeated probes passed |
| www.videolan.org | Yes | Project homepage inspected; displayed binary downloads use get.videolan.org; repeated probes passed |
| www.samba.org | Yes | Project homepage inspected; direct hosting (Hetzner-range IP), no third-party CDN alias; repeated probes passed |
| www.ffmpeg.org | Yes | Project homepage inspected; direct hosting, no third-party CDN CNAME; repeated probes passed |
| www.opensuse.org | Yes | Project homepage inspected; served via the project's own reverse proxy; no third-party CDN signal; repeated probes passed |
| www.gimp.org | No | Fastly DNS alias |
| www.esa.int | No | cdnmix.net DNS alias; delivery behavior unreviewed |
| www.cisco.com | No | akadns.net alias; conservative delivery-network DNS exclusion |
| www.python.org | No | Fastly DNS alias |
| www.caltech.edu | No | Cloudflare DNS/response signals |
| one-piece.com | No | CloudFront response headers, despite CNAME equaling the hostname |
| www.fom-international.com | No | X-Served-By plus X-Timer cache signal |
| www.r-project.org | No | Alias to a CRAN archive host; bulk-content exposure unreviewed |

Enabled entries were chosen through homepage review and network probes performed
by this project, not copied from a published "safe REALITY site" list. Sources
are the actual project websites and upstream selection criteria. Historical
suggestions are attributed individually where applicable:

- https://github.com/XTLS/REALITY/blob/main/README.md
- https://www.v2ray-agent.com/archives/1689439383686
- https://x.com/v2rayagent/status/2093709520556208466 (risk context, not an allowlist)

Reviews were made from a local development machine whose egress region was not
independently verified. They are **not production VPS or multi-region
measurements**, and candidate records state this explicitly. Known CDN signals
cause conservative exclusion from automatic selection; they do not prove a
particular endpoint permits exploitable cross-SNI forwarding. Missing signals do
not prove dedicated hosting. Even a normal homepage can serve large content or be
used to consume fallback bandwidth. That risk remains recorded in enabled entries:
homepage inspection does not certify an entire site.

## Selection rules

1. Prefer ordinary, stable HTTPS websites whose serving role can be reviewed. Do
   not approve based on brand, university status, popularity or hostname count.
2. Do not automatically approve bulk-download/update services or unreviewed
   shared endpoints. Many hostnames behind one shared network add little diversity.
3. Require a complete review and a qualifying stored probe before setting
   `auto_select: true`. Catalog validation rejects missing provenance, invalid
   hostnames, incomplete reviews and incompatible enabled entries.
4. Fresh probes on the receiving node are still required; stored review data does
   not replace live compatibility checks.
5. Retire entries by clearing `auto_select` and explaining why. Disabled records
   remain available for maintenance audits but never enter the automatic scan pool.
   Catalog changes never modify saved listeners.

## Runtime behavior

- Load only enabled catalog entries; shuffle and sample without replacement.
- At most 10 hosts per batch and 30 per scan; a smaller pool is probed once.
- Up to 5 concurrent probes, 5 seconds per probe, 35 seconds per scan.
- A probe dials at most 2 validated IPs concurrently, interleaving IPv4 and IPv6
  with a 200 ms fallback delay and a 1-second limit per TCP attempt. A successful
  connection cancels the remaining attempts; the probe timeout still covers DNS,
  TLS and HTTP checks.
- Stop once a batch brings the total to at least 3 eligible targets, or when the
  pool is exhausted. One or two qualified results can still be returned.
- Reject DNS canonical names matching known delivery-network suffixes, and reject
  Cloudflare, CloudFront, Akamai and Fastly-style header signals. These checks are
  deliberately conservative, not a complete CDN classifier.
- Require a trusted matching certificate, TLS 1.3, h2, X25519 or X25519MLKEM768,
  a successful non-redirecting HTTP `HEAD /`, and no delivery-network signal.
- Read at most 4 KiB from `/cdn-cgi/trace`; never follow redirects. Bound response
  headers and bypass environment HTTP proxies. DNS results are validated and the
  checked address is dialed directly; private and reserved ranges are blocked.
- Keep handshakes within `min(1500, max(300, fastest * 3))` milliseconds and pick
  randomly inside that window. Return probe observations and the check timestamp.
- When no candidate qualifies (including an empty enabled pool), `selected` is
  null. Never fall back to Microsoft or to a disabled candidate.

## Endpoint and new-listener flow

The authenticated `POST /api/v1/listeners/reality/scan` endpoint accepts no custom
targets and allows one scan per handler at a time. `POST /api/v1/nodes/reality/scan`
is its route-group alias. Use it on the panel that will run the listener; remote
callers can go through the cluster proxy. The local form does not probe a separate
remote server.

Only the new-listener form requests a scan automatically. Explicit rescan/change
actions can replace the target and SNI; editing fields cancels outstanding results.
Manually changing a proposed destination clears SNI and server names that still
match the scan's automatic values while preserving independently customized names.
Empty names are derived from the new destination on save and in exported links.
Saving, editing, cloning, restarting and upgrading never rotate a target
automatically. An explicit destination is always required, including for API
callers.

Fallback throttling is a separate policy. The upstream README warns that fixed
throttling parameters can themselves be a detectable pattern. This scanner neither
changes throttling nor tests arbitrary-SNI forwarding or traffic exhaustion.

## API compatibility and example

Creating or updating a REALITY listener requires an explicit, nonempty
`reality-config.dest`. Requests that relied on the old Microsoft default or on a
destination inferred from SNI return HTTP 400. Saving does not run a scan. Missing
credentials are still generated on save, and existing saved destinations are not
changed automatically.

To use automatic selection from an API client:

1. Call `POST /api/v1/listeners/reality/scan` (alias
   `POST /api/v1/nodes/reality/scan`) on the panel that will run the listener with
   `Authorization: Bearer <jwt>` and no request body.
2. If `selected` is null, retry or choose a target manually. Otherwise copy
   `selected.target` into `reality-config.dest` in the listener configuration.
   The scan only returns a proposal; it does not save a listener.
3. JSON-encode that configuration into the request's **string** `config` field
   and submit it to `POST /api/v1/listeners` (alias `POST /api/v1/nodes`).

Example creation body; replace `chosen.example.com:443` with the selected target
or an operator-reviewed destination, and pick an available listening port:

```json
{
  "name": "reality-node",
  "protocol": "vless",
  "port": "10443",
  "enabled": true,
  "config": "{\"reality-config\":{\"dest\":\"chosen.example.com:443\"}}"
}
```

`chosen.example.com` is a placeholder, not a candidate. Empty server names are
derived from the destination. For updates through `PUT /api/v1/listeners/{id}` or
`PUT /api/v1/nodes/{id}`, keep the saved destination unless deliberately changing
it, and preserve the other listener fields and credentials. Update requests
replace the listener rather than partially patching it. When deliberately changing
the destination, also update any nonempty `reality-config.server-names` and
`access_sni` that refer to the old target; API saves preserve explicitly supplied
names.

## Maintenance

Run from the backend directory on the network you want to document:

```sh
go run ./cmd/reality-target-audit -vantage 'Describe the actual server/network' > candidate-review.json
```

The CLI checks every catalog entry, including disabled ones, sequentially with
bounded per-target timeouts. It only prints observations and never changes the
catalog, promotes candidates, writes to a database, or updates listeners. Review
the report, investigate hosting/content risks, then deliberately update the
candidate record and rebuild. The automatic API cannot probe disabled entries.

Repeat reviews when availability, hosting, certificates, redirects or risk reports
change. Expanding the list requires a source and an actual review, not a quota.
Stored reviews are historical evidence, not a promise of ongoing availability.

## Verification

```sh
go test -race ./internal/mihomo/realityscan ./internal/listener ./internal/router ./cmd/reality-target-audit
```

Automated tests use local TLS servers and synthetic probes, not public websites.
They cover provenance/approval gates, exclusion of disabled entries, small and
empty pools, batching, concurrency, cancellation, address guards, compatibility
and CDN signals, required destination validation and save stability. Algorithm
tests use synthetic hostnames, so real candidates are not retained merely to meet
a test's size assumption.
