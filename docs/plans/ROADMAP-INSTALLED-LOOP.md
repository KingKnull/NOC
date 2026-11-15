# Installed monitoring and platform recovery qualification

Active roadmap objective, 15 November 2026. Resume after ROADMAP-RECOVERY-002.
The current shared platform test package compiles; the installed Telegraf1.40.3
binary and cached VictoriaMetrics image are available. Sentinel source, processes
and dedicated scenarios remain reserved for their owner.

Acceptance:

1. Freeze current source with the existing commit-lab snapshot functions. Retain
   the manifest and archive, exact original runner bytes, executable/image hashes
   and commands. Source drift or skips cannot qualify a run.
2. Execute the existing monitoring-loop scenario against a newly created private
   PostgreSQL17 cluster and authenticated disposable VictoriaMetrics container.
   Validate every connected stage: enrollment, sampled fault, replay accounting,
   independent paging callbacks, incident response, numeric clear, assessment and
   real store queries. Record controlled-target/SQL-identity limitations.
3. Resolve related non-native failures without changing contracts or relaxing
   evidence validators. Preserve baseline failures and actual process cleanup.
4. Continue the existing Linux-reliability/commit-recovery scenarios and full
   platform quarantine/installation/current-content qualification where their
   declared prerequisites exist. Exclude dedicated native scenarios explicitly.
5. Record independent implementation/verification/qualification fields in the
   existing task/backlog/build/status records. Preserve the entire G0–G6 and
   capability roadmap; these component labs do not substitute for organizational
   estate, commissioned IdP, independent humans, full coordinated multi-store
   recovery, HA/PITR/offline release or accepted production operation.

Use `/var/tmp` for short disk-backed private lab scratch and an explicit Go cache.
Start only uniquely named new test resources and stop only those resources. No
operational database, collector, gateway, deployment or credentials are changed.
