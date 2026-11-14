# Service diagnosis: DNS, TCP, certificate and HTTPS

This is the first implemented increment from the [SEC503 assessment](SEC503_PRODUCT_IMPROVEMENTS.md). A fixed `probe_service` collector profile now feeds the existing Telegraf admission, coverage receipts, numeric policies and alert/incident response cockpit. Four numbered stages separate observed failures from unavailable evidence in the existing React/Vite console.

## Configure and use

1. Enroll a Telegraf integration for the service asset and collector site using the existing [collection workflow](TELEGRAF_COLLECTION.md). Each integration monitors one asset.
2. In **Integrations → Collection template**, select **Service diagnosis · DNS / TCP / TLS / HTTPS**. Specify the HTTPS health URL, resolver IP, A or AAAA query, expected HTTP status, certificate warning days, and system or managed CA trust.
3. Have a different authorized lead/admin approve the proposed collector revision. Export its configuration and install it on the collector through the existing commissioning process. Approval replaces the asset's expected-check profile; drain old buffered revisions before changing configuration or credentials.
4. For managed CA trust, provision the approved CA bundle at `/etc/telegraf/service-ca.pem`. The separate NOC ingress trust/credential files remain necessary. HTTP TLS verification cannot be disabled.
5. Inspect **Service diagnosis** in the integration. Each stage shows its freshness state, original source/admission clocks, retained receipt and sample fingerprint. The panel refreshes every 30 seconds and has an explicit refresh control. Related alerts and linked incidents include the same scoped snapshots.
6. In the numeric policy editor, **Replace draft with service diagnostic rules** creates seven starting rules. Review actual series, thresholds and fault/clear exercises, validate the draft, then follow the existing independent approval process. Collector approval alone does not enable numeric failure alerts.

Example settings JSON (all settings are strings):

```json
{
  "url": "https://service.example/health",
  "resolver": "10.0.0.53",
  "record_type": "A",
  "expected_http_status": "200",
  "certificate_warning_days": "30",
  "tls_trust": "system"
}
```

The URL must name a DNS host and use HTTPS, with at most 256 bytes and no embedded credentials, query or fragment. Resolver settings require a literal unicast IP. Status codes are 100–599; warning windows are 1–365 days. Local private/loopback targets remain subject to the organization's collector placement and approval policy.

## Interpret the stages

| Stage | Retained evidence | What it establishes |
| --- | --- | --- |
| DNS | Result code, RCODE, query duration; selected resolver/domain/type | A resolver response such as NOERROR, SERVFAIL or NXDOMAIN, or a timeout/query error. NOERROR does not prove an expected answer address. |
| TCP | Result code, connection duration; service host/port/protocol | Connection establishment or a connection error/timeout. It does not distinguish every refusal, packet drop or path cause. |
| Certificate | Verification code, expiry seconds and validity dates; certificate source | Inspection and verification of the first presented certificate. Exact verification errors remain local to the collector. |
| HTTPS | Result code, status, expected-status match and duration; URL/method | An independently TLS-verified HTTP response or request/read/timeout failure. An HTTP 503 response differs from a failed connection. |

These are four independent probes. DNS uses the selected resolver; TCP, certificate and HTTPS inputs use the collector's system resolver. They do not reconstruct one transaction, prove root cause, or establish device availability/service restoration. Certificate inspection uses Telegraf's own certificate verification behavior; the HTTP input separately verifies the TLS server before making a request.

Each input has a five-second timeout. HTTPS uses GET, follows no redirects and caps reading at 64 KiB. The profile exports fixed numeric fields and approved target tags; it exports no response body, DNS answer records, certificate subjects/chains, or free-form error strings. The source config revision remains an identity tag and hostname tagging is omitted for this profile.

Approval adds `telegraf:probe:dns`, `:tcp`, `:tls`, and `:http` alongside agent heartbeat/sample checks, with the approved freshness budget, 60-second gap delay and 600-second initial grace. Failed probes with returned samples are observed evidence; a missing certificate sample stays unavailable and eventually triggers its coverage gap. The seven numeric presets cover DNS result/RCODE, TCP result, certificate verification/expiry, HTTPS result/status match. They use 60-second sampled firing/clear delays, separate selected-value gap alarms, and a seven-day expiry recovery margin. DNS result and RCODE rules can both fire for one resolver response error; review which alerts your operating policy needs.

## Evidence and access

`GET /api/v1/workspaces/{ws}/connectors/{id}/diagnostics` reads the approved binding and retained evidence only. It accepts no query fields or arbitrary target and performs no network probe. Current connector/asset/site access applies. Alert and incident response snapshots include at most five visible service assets from their existing bounded relationships; they do not discover a blast radius.

Stage evidence commits after the external telemetry store accepts a batch, in the same operational transaction as coverage and numeric state. Equal-clock changed evidence rejects the commit; retries preserve original receipt and admission clocks. Raw store writes can remain after a failed operational commit: external storage and PostgreSQL are not a distributed atomic transaction. The diagnostics snapshot verifies the retained stage fingerprint/configuration binding before interpreting it. Earlier revisions, stale, missing or corrupt evidence cannot show a current successful stage.

Coverage history has an explicit bounded exception to its general metric-value exclusion: service receipts expose these allowlisted diagnostic values, approved target identity and sample fingerprint. Receipt history is not a complete detector-transition history.

## External event semantics

The generic source-event contract now accepts optional `signal_kind`: `availability`, `performance`, or `security`. Omission preserves legacy availability. The kind cannot change within an occurrence. Only availability transitions update asset state/last-seen or count toward active availability outages; performance/security clears cannot establish restoration. Security findings bypass ordinary asset maintenance suppression. Existing source transitions, deduplication, ordering and quarantine remain in force; this does not implement an IDS adapter or security investigation lifecycle.

## Validation and remaining qualification

Backend regression tests exercise approval/configuration, fixed field and target validation, read-only access, original receipts/replay, stale/corrupt evidence, same-clock conflict rollback, store failure, missing stages, scope/config replacement, numeric-alert/incident integration and event semantics. Frontend component tests exercise distinct outcomes, stale/context changes, malformed data, escaping, exact preset identities and cockpit freshness.

The focused backend regressions and 31 related frontend component tests pass, as do the frontend type check/build and two service API-contract checks. [Offline Chromium verification](../artifacts/verification/service-diagnostics-browser.json) passes 900/420/320px layouts, native Enter/Space evidence disclosures and distinct observed/missing/stale/context states. It uses the real TSX, application typography and bundled fonts; it does not test hydrated application requests or permissions.

During verification, independent edits were also being made in the shared workspace. The full backend suite reached one failing concurrent log-ingestion test (`TestLogAuthenticationScopeAndQueryAbuse`). The wider frontend suite encountered the new log CSS import in its existing static renderer, and the general API route inventory encountered a concurrent shared-view route/contract mismatch. These failures are outside the service increment; a fully green repository/release is not claimed. Early service and native contract checks used a temporary Go overlay excluding incomplete concurrent log integration; final focused backend checks ran directly against the workspace.

An opt-in native test runs installed **Telegraf 1.40.3** against temporary local DNS and HTTPS fixtures. It passes successful probes, SERVFAIL plus HTTPS 503, and an untrusted certificate; actual JSON field/tag output passes backend admission validation. The lab substitutes an ephemeral DNS port, temporary CA path and file output for operational ingress, and changes no installed collector configuration or service.

```bash
cd backend
NOC_SERVICE_PROBE_INSTALLED_TEST=1 go test ./internal/platform \
  -run '^TestServiceProbeInstalledTelegrafContract$' -count=1 -v
```

This is local contract verification. Actual deployed collector → authenticated ingress → VictoriaMetrics/PostgreSQL behavior, managed CA distribution/rotation, collector restart/buffering, real resolver/vendor failures and production capacity still require commissioning. Flow/Zeek/IDS integrations, packet investigations, baselines/forecasting and original training labs remain separate roadmap increments.
