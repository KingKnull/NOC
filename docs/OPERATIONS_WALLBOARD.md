# Operations wallboard

The wallboard extends the existing React/Vite operator console with a read-only
display of the current authorized command-center summary. It uses the existing
workspace/site-scoped API and its server-ranked attention records; it does not
create incidents, acknowledge alerts, dispatch messages or infer healthy
infrastructure from an empty queue.

The visual direction keeps AETHER ATLAS's dark operations surfaces and semantic
severity colors. Large tabular counts and a full-width snapshot-status rail are
the signature elements: operators can see recorded work and data uncertainty
from a distance. The layout uses three columns on large displays, two on
intermediate displays and one on small screens. No external inspiration assets
or runtime services are used.

Open the wallboard from the console toolbar. Its native modal dialog keeps
background controls out of keyboard focus and restores the launching control
when closed. Exit remains visible, Escape exits, and fullscreen is an optional
user-triggered browser request. Fullscreen failure leaves the ordinary wallboard
window usable.

The component requests the existing `/command-center` endpoint when opened,
when authority/snapshot context changes, and every 30 seconds. Requests are
abortable; authority/base changes immediately exclude prior results, and an old
response cannot replace a new request. HTTP 401/403/404 remove displayed records
and show session/access instructions. Other refresh failures retain only the
same-authority snapshot and explicitly label it as retained after a failed
refresh. Malformed or foreign-workspace summaries cannot replace verified data.

Snapshot timestamps, refresh outcome and stream connection are separate facts.
At 90 seconds old a snapshot is labeled stale even if the stream is connected.
Invalid or significantly future clocks are unverified. Suspended/archived
workspaces and paused streams show retained records, never live operating health.
Missing categories show unavailable values; the wallboard never substitutes zero
for a category the API did not return.

Six panels show active faults, unowned work, overdue original response deadlines,
collection gaps, major incidents and service evidence needing review. Counts are
the server's scoped whole-query totals. Each panel displays at most four of its
at-most-eight supplied rows in their server order and identifies additional
records. Exit to the ordinary queues for investigation and operational changes.

Component validation lives in `frontend/tests/operations-wallboard.test.mjs`.
It checks bounded rows versus full totals, unavailable categories, explicit
uncertainty, scope and malformed-response rejection, deadlines/ownership, and
escaped untrusted text. Installed large-screen, keyboard, fullscreen, screen-reader
and poor-connectivity acceptance still require actual browser/operator evidence.
