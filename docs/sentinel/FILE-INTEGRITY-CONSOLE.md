# File-integrity console review

The native SENTINEL console inspects retained observations of configured exact
file paths. It uses the existing React console and workspace/site authorization
path; it does not display file contents, identify a modifying actor, change files
or infer intermediate activity between captures.

Select an agent and a retained file snapshot. The list contains at most 16
summaries; file metadata loads only after selection. Each capture contains at most
256 unique policy file IDs and canonical paths. Search, state filters and
25/50/100-row paging apply to the selected capture. The table scrolls horizontally
and supports keyboard focus; each path has an exact identity/timestamp disclosure.

Device and inode IDs, UID/GID, link counts, sizes, octal modes and hashes remain
exact strings. Values outside the protocol bounds fail closed. UID/GID are uint32,
size is nonnegative int64, and device/inode/link fields are uint64. File timestamps
retain canonical UTC nanosecond precision. Empty metadata is shown as not observed,
not as a measured zero. The numeric string `0` remains visible when actually
observed.

| Observation | Console meaning |
| --- | --- |
| `present` | Stable observed metadata and SHA-256 for the configured path |
| `missing` | No file observed at that path after validating its parent identity; no file metadata or digest |
| `unreadable` | Collection failed; absence cannot be established |
| `unstable` | A stable observation could not be captured; no stable metadata/digest |
| `unsupported` | The path could not be collected under the supported policy; no stable metadata/digest |

Only complete captures can establish a reviewed baseline. Partial captures retain
both usable and failed observations; unavailable captures may retain failed rows.
Neither establishes file absence through comparison. Missing rows in a result,
an empty retained history, or empty change arrays do not establish coverage or
unchanged files.

## Baselines and comparisons

The observation identity and current reviewed baseline appear separately. A first
capture has no reviewed comparison baseline and no inferred changes. The first
baseline review records a reference; it does not invent prior file state.

Comparisons require complete observations with the same file policy, exact path
set and parent directory identities. Policy/scope changes and any parent identity
change suppress all inferred changes. Comparable paths can report `created`,
`missing`, `replaced`, `content_changed` and `metadata_changed`; a present path can
have several kinds together. The changes view preserves exact before/after
metadata and states. A retained baselined snapshot keeps its prior comparison
reference, while the current baseline pointer is displayed separately.

A lead or administrator reviewing a baseline must differ from both the
configuration proposer and configuration approver. The UI requires active agent
authority, a pending complete capture and matching current configuration
revision/hash. Backend authorization, current actor scopes, protected original
integrity, policy, version and observation ordering remain decisive.

Submitting a review sends a reason and expected snapshot version. The console
locks duplicate submissions and validates the returned scope, original metadata,
reviewer, incremented version and baseline pointer. A lost or invalid response
holds the action as uncertain until an explicit retained-snapshot refresh
succeeds. Switching agent, workspace, actor, permissions or current configuration
clears local selection; late responses cannot restore the former scope.

## Verification and boundaries

Focused helper/React markup checks:

```sh
node frontend/tests/sentinel-fim.test.mjs
```

Hydrated browser checks use an isolated, visibly labeled page with intercepted
synthetic API responses:

```sh
node scripts/smoke-sentinel-fim.mjs
```

The runner uses installed Playwright and Chrome (`NOC_CHROME_BIN` can override the
Chrome path). Source hashes, outcomes and 320/420/1100px screenshots are retained
under `artifacts/verification/sentinel-fim/`. Sandbox restrictions may require
approval to launch Chrome. The fixture sends no data to an installed API or host.

These checks verify console behavior only. Installed collector, mTLS,
authorization/RLS, protected-original integrity, baseline transaction, retention,
recovery, fleet and production qualification require their separately retained
backend/native evidence. This console change adds no database migration or
production configuration.
