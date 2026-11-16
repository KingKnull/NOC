# Sentinel fair input attempts — ADR-035

Accepted for SEN-DRAIN-035, 16 November 2026. Both native and standalone log
delivery select at most eight originals using round robin between pending input
IDs, continuing after the last selected input on each verified selection. Baseline
starvation test attempts only one of 23 inputs when eight early originals are
rejected. Keep legacy ordered Pending/startup/recovery unchanged.

A queue scan keeps at most batch-size sorted metadata heads per input. Only
selected records are decrypted/validated; failure poisons the queue preserved.
Within-input generation/offset precedence remains; event ID breaks ties. Rejecting
one input never acknowledges/removes its originals or admits an input's later
generation ahead of its earlier head. Item-specific receipt authority, source
checkpoints, encrypted files and accounting are unchanged.

The volatile cursor needs no migration/fsync and resets on reopen. Restart can
retry earlier inputs before completing another round; continuous restarts do not
promise fair elapsed-time service. No global FIFO, priority, source admission or
fleet fairness claim. Network backoff and corrupt-original failure still apply.
Bounded heads avoid a persistent secondary index and its recovery/mutation risks;
cost remains one O(queue-size * log(batch-size)) metadata scan per attempt and
O(pending-inputs * batch-size) candidates. A heap/index remains an option only if
measurements justify the extra state. Downgrade reads unchanged originals and
restores older scheduling. No store, broker, dependency or API change.

Verification/installed workload and limits are recorded in the
[plan](../plans/SENTINEL-FAIR-DRAIN.md) and task record; production changes require
separate authorization.
