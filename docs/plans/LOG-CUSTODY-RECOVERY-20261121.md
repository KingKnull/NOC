# Log reliability, recovery and custody — 21 November 2026

User-authorized scope: complete status timing, investigate prior process kills,
prove log→rule→alert→incident, recover the retained native queue, verify durable
central storage, and add deletion/rewrite evidence for source and central logs.
Single agent; preserve concurrent Svelte/rule work and all prior evidence.

1. Fix observation clocks and regress arrivals during API reads. IMPLEMENTED;
   21 focused Python cases pass, including genuine future-clock warnings.
2. Inspect available signal/oom/service evidence; validate local recovery without
   claiming an unknown SIGKILL sender. Audit tooling/root authentication are absent;
   prepare explicit Linux syscall audit rules rather than bypassing privileges.
3. Recover original queue bytes non-destructively into a separately approved
   historical archive source using existing bounded ingestion. Validate encrypted
   queue, stable identities/raw hashes and existing receipt provenance first;
   preserve an old→new identity manifest. Backfill is excluded from live detection.
   Do not restart native collection, rewrite quarantine, acknowledge/delete the
   old queue, or claim an archive import repaired the original receipt identity.
4. Verify on-machine protected originals and search retention, exact rereads and
   source-deletion survival with isolated labelled test files. Preserve selected
   test evidence in the existing evidence/custody mechanism.
5. Add a local custody monitor with persistent expected ciphertext hashes,
   bounded source-file metadata/prefix checks and an authenticated append-only
   diagnostic ledger. Detect post-baseline central deletion/rewrites, source
   disappearance/truncation/replacement, and monitoring gaps; legitimate rotation
   is evidence requiring context, not automatic proof of an attacker.
6. Forward custody events through UF and run one specifically scoped, independently
   approved labelled rule→alert→incident test. Keep existing rule states/settings;
   retain test provenance and verify the real protected original/evidence bundle.
7. Prepare Linux auditd and Windows log-clear forwarding methods for separately
   commissioned remote hosts. No remote host/credential was supplied; do not claim
   deployment there. Same-host root or storage/key compromise needs independently
   held anchors/off-machine or WORM backup; local hashes are not root-proof.
8. Run security/recovery/failure tests, validate actual central persistence and
   collector independence, update records and report exact remaining limitations.

No destructive migration, production rollout, broad rule activation, firewall
change, credential bypass or deletion of actual operational logs is authorized.
Only isolated explicitly labelled fixtures may be removed/truncated for tests.
Root-only installation commands remain prepared until valid host privileges exist.
