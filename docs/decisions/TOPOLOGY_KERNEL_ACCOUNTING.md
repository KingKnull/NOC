# Native socket accounting and retained-original compatibility

ADR-039; 17 November 2026. Accepted for development under the authorized roadmap.
NET-TOPOLOGY-004 extends NET-004/TEL-004; full requirements remain open.

Application read, ignored, duplicate and truncated counters cannot measure kernel
socket queue drops. Read Linux `PACKET_STATISTICS` on the same exclusively owned
AF_PACKET socket before closing it. The socket is new for each finite collection;
the statistics window begins before binding and ends after the final statistics
read. Capture processing timestamps remain separate. The kernel returns two
native-endian unsigned32 counters and resets them on read. `tp_packets` includes
`tp_drops`; packets queued at the final snapshot can exceed application reads.
Values can wrap modulo2^32. Report observed counter values and width, not an
exhaustive traffic census, a protocol-specific loss rate or a network SLA.

The additive optional `stats.kernel` original field is schema1 with explicit
`measured`, `unsupported` and `unavailable` states. Only measured states carry
received/dropped counters. Retain actual socket receive-buffer size, bounded
window timestamps and fixed non-sensitive reason codes. An absent legacy field
means unknown; it never implies zero drops. Failed accounting, read, cancellation
and close operations remain errors and cannot become successful queued captures.
Finalize diagnostics before closing even on capture failure. An unsupported
kernel facility may continue with explicit uncertainty.

The private spool validates originals before aggregating observed counters and
record state counts. Its status scope includes retained pending and acknowledged
captures, excludes failed unretained captures, and is not central fleet telemetry.
Failed CLI captures emit bounded statistics without original bytes, paths,
credentials or arbitrary error text; no enqueue or delivery success is implied.

Keep topology batch wire schema1, HTTP admission, receipts, database schema032,
permissions, quotas and exact retries unchanged. New readers accept legacy
originals without adding fields to their retained bytes. Older strict binaries
cannot read new originals containing `stats.kernel`. Rollback stops capture and
preserves the complete spool; use a compatible new reader to inspect/drain new
records. Never strip/rewrite accounting fields, digests or receipts to permit a
downgrade. No destructive migration, new database, service, dependency or device
operation is introduced.

The same increment improves existing signed-current-page topology navigation and
bounded SVG zoom. Previous pages are reauthorized through their issued cursors;
this does not provide historical-generation browsing. Refresh, scope changes and
expiry retire navigation history. Graph/list evidence semantics remain unchanged.

Verification: meaningful result/ABI/error/reset tests, mixed-version durable
restart and exact HTTPS retries, isolated real socket saturation/cancellation/
reopen tests, actual restricted PostgreSQL admission and accessible browser
controls. Preserve failed evidence and exact prerequisite skips. Synthetic veth
traffic does not qualify physical link loss, vendor estates, production capacity,
operator or screen-reader acceptance, central fleet operation or host-loss recovery.
