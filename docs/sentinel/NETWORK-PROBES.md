# Native bounded network and service probes

The optional `probes` collector performs real TCP, selected-resolver DNS, verified TLS certificate and HTTPS checks. The same `BuildSchedules` factory connects it to local `collect-once`/`observe` and enrolled collection → encrypted queue → mTLS receipt delivery. Existing Telegraf/device collection and identities are preserved. These are independent configured observations; no root cause, global application availability, complete transaction or verified recovery is inferred.

This follows the source/privacy/approval direction of [platform service diagnostics](../../backend/internal/platform/service_diagnostics.go) and [the threat model](../THREAT_MODEL.md). The native implementation adds literal-address pinning and per-host address checks; it does not silently replace or claim equivalent installed qualification for existing Telegraf stages.

## Optional configuration and scope

`probes` is nil/omitted when absent, preserving existing schema-version-1 canonical hashes. Its explicit normalized configuration enters the managed hash and needs an approved increasing revision. Old clients that do not understand the section reject it. Existing sample/enrollment/receipt wire shapes are unchanged.

The following is an example configuration, not evidence that the hosts or addresses exist or are approved in a deployment:

```yaml
probes:
  enabled: true
  interval: 10s
  timeout: 5s
  target_timeout: 1s
  max_targets: 4
  max_response_bytes: 65536
  max_measurements: 4096
  allowed_hosts: [health.example, dns.example, 10.20.1.10]
  allowed_addresses: ["10.20.1.10:443", "10.20.1.10:5432"]
  allowed_resolvers: ["10.20.1.53:53"]
  targets:
    - id: health
      kind: https
      host: health.example
      port: 443
      allowed_ips: [10.20.1.10]
      resolver: "10.20.1.53:53"
      record_type: A
      path: /health
      expected_http_status: 200
      tls_trust: system
    - id: database_port
      kind: tcp
      host: 10.20.1.10
      port: 5432
    - id: selected_dns
      kind: dns
      host: dns.example
      resolver: "10.20.1.53:53"
      record_type: A
      expected_ips: [10.20.1.10]
```

Kinds are exactly `tcp`, `dns`, `tls` or `https`. IDs are stable bounded lowercase identifiers. Hosts are exact lowercase ASCII DNS names or canonical literal IPs. Each connecting target requires a positive numeric port and approved IPs; a literal host defaults its `allowed_ips` to itself. Hostname targets require an explicit per-target `allowed_ips`, selected literal resolver and A/AAAA record type. Every target IP:port must also appear in the global `allowed_addresses`. The selected resolver IP:port must independently appear in `allowed_resolvers`. Resolver approval covers bounded UDP and same-endpoint TCP fallback.

There are no CIDR ranges, wildcards, ambient proxies, custom resolver endpoints, unspecified/multicast/broadcast/link-local or scoped/mapped IP aliases. RFC1918 and explicitly selected loopback addresses are legitimate scoped destinations. Link-local metadata-style destinations are refused. DNS, TLS SNI, HTTP authority and the target's configured host remain bound together; credentials, custom headers, cookies, custom methods and request payloads are not supported.

At most 16 targets, 64 exact host entries, 128 literal endpoint entries and 16 resolvers are permitted. Up to 16 IPs belong to one target. Scheduling is 1 second–1 hour; target timeout is at least 100ms, and the collection timeout must cover all configured target deadlines plus 100ms. This reserves time to publish genuine observations rather than discarding them after an oversized sequential schedule. Body bounds are 4–256 KiB, headers are 16 KiB, numeric measurements at most 4096. Total YAML remains at most 64 KiB. Unknown/duplicate keys, implicit types and incompatible limits fail validation.

## Resolution and connection boundary

Only the selected literal resolver is queried; no system DNS, search domain, hosts-file or secondary-resolver fallback occurs. The bounded codec sends a fresh random-ID standard A/AAAA question and checks response ID/opcode/question/type/class, lengths, record counts, names/compression bounds and trailing bytes. DNS messages are at most 4096 bytes with at most 32 answer plus 32 authority/additional records. A truncated UDP reply may use DNS-over-TCP at the same selected IP:port; its length prefix and response are bounded. Unsupported extended response codes and malformed replies remain errors.

Contained CNAME chains in a single validated response are supported with bounded loop detection. No new alias query or outbound alias connection is issued. Connection probes validate every final returned address against that host's specific approved IP set and the global endpoint allowlist. A changed address fails closed, even if it was globally approved for a different target. Only the first deterministically sorted approved address is dialed. There is no failover to an unapproved address, hostname redial or redirect destination.

DNS probes do not connect to returned answers. They retain actual response code/count/latency and compare nonempty returned addresses against `expected_ips`. A match does not establish completeness of an expected address set or application availability. NOERROR without an address is not a successful application lookup; the answer count/match remain explicit. DNS responses remain resolver/network claims; this codec is not DNSSEC validation or packet-evidence preservation.

## Observations and missing data

Each target has capability source `probe.<id>`, with aggregate `probes` state. Numeric fields carry exact strings, bounded labels and immutable enrolled/configuration provenance when queued:

| Observation | Meaning |
| --- | --- |
| `probe.tcp_connected` / `probe.tcp_latency` | Actual connection attempt result and elapsed nanoseconds; a failed DNS preflight has no invented TCP result |
| `probe.dns_rcode`, `probe.dns_answers`, `probe.dns_latency` | Selected resolver's observed response code, final unique address count and query duration |
| `probe.dns_expected_match` | Nonempty DNS response addresses all match the configured expected allowlist; no expected-set completeness claim |
| `probe.tls_verified` / `probe.tls_latency` | Normal chain/hostname/time verification attempt and elapsed duration |
| `probe.certificate_not_before`, `not_after`, `expiry`, `warning` | Verified leaf validity/expiry in seconds and configured warning-window predicate, bound to the leaf SHA-256 label |
| `probe.http_status`, `probe.http_expected_match`, `probe.https_latency` | Actual HTTPS response code, approved status predicate and total request duration after DNS preflight |

Timeout, refusal, NXDOMAIN/other response error, missing address, unapproved resolution, bad certificate, body/read/header limits and malformed response remain explicit target states. Already observed DNS/status/latency may be retained when a later phase fails. Missing fields are omitted; no response/certificate/status is fabricated. A known failed attempt can have measurements plus partial capability. Collection time is a source claim at collection start; these sequential probes are not an atomic shared snapshot.

## TLS and HTTPS

TLS 1.2 or newer uses normal verification of hostname, validity, chain and trusted roots. `tls_trust: system` uses the deployment's system trust. `tls_trust: pinned` requires public `ca_pem` in the approved managed configuration, at most 16 KiB/four certificates; no CA file/key path or disabled verification is accepted. Public probe CA configuration does not change the separate local control-plane server CA or enrolled client identity. Only a verified leaf's timestamps/fingerprint cross the measurement boundary; failed verification does not export subject names or invent validity evidence. `certificate_warning_days` defaults to 30 (1–365).

HTTPS uses fixed GET, an explicit bounded path (default `/`), expected status (default 200), no query/fragment or credentials, no ambient proxy, no reused connection and no redirects. It dials the already verified literal IP with the approved hostname for TLS/HTTP identity. Redirect status is an observed unexpected response; its destination is never requested. Response bodies are discarded within the byte/deadline limit and never exported. Status match alone is not body/content validation, application recovery or SLA proof.

## Verification and limits

Tests use real disposable UDP/TCP/TLS/HTTPS endpoints for success, refusal, selected DNS response codes, A/AAAA, bounded aliases, TCP fallback, timeout, malformed/looping/identity-mismatched DNS, per-host rebinding, trust failure, HTTP503/redirect/body caps, real local CLI and enrolled daemon/outbox/mTLS receipt replay. Fixture services are explicitly test data. [This phase evidence](verification-probes.json) records exact source/binary identities and executed outcomes; earlier phase records remain unchanged.

Production/resource/installed qualification remains **UNQUALIFIED**. Central numeric projection/conditions/service diagnostics mapping, site egress/firewall policy, DNSSEC or retained raw packet evidence where required, distribution/TLS/DNS interoperability, hostile long-lived/header/handshake cases, resource/latency benchmarks, signed packaging/renewal and multi-store recovery require their own installed evidence. Native probes do not reuse Telegraf observation keys or manufacture its established evidence contracts.
