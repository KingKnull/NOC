# Producing installed evidence for the evidence agents

TEL-023 (osquery) and TEL-024 (Zeek) both leave `partial` only when a **real
enrolled host** reports through the real path. No test in this repository can
produce that: a fixture that submits to a fixture proves the code, not the
installation. This runbook is the one procedure that produces evidence the
platform itself accepts.

## What counts, and what does not

| Looks like evidence | Actually proves |
| --- | --- |
| `go test ./...` green | the code paths work against a fixture |
| `selftest` output | **this binary's local path only** — configuration, key, capture, sealing, and that the envelope verifies against its own key |
| A `201` from the submission route | one submission was authenticated and retained for one enrolled identity |
| The projected host state / run projection | what the platform can currently support from what it retained |
| A correlation answer | what the named sensors actually observed, and nothing about what they did not |

`selftest` records therefore carry a digest **and** a fixed `does_not_prove` list.
Editing one check invalidates the digest (`agentproof.VerifyEvidenceDigest`), and
the record is never evidence of enrollment, acceptance or completeness.

## TEL-023 — osquery host

```bash
# On the host -----------------------------------------------------------------
make agent AGENT_VERSION=0.1.0                  # or install the packaged binary
./bin/noc-osquery-agent generate-key --out /etc/noc/agent.key

# Operator, once --------------------------------------------------------------
#   1. enroll the host            POST /osquery/hosts
#   2. enroll the public key      POST /osquery/agent/keys
#   with pack_id / pack_revision / pack_hash copied from the reviewed revision.

# On the host -----------------------------------------------------------------
sudo install -m 0600 agent.json /etc/noc/agent.json        # pins the revision above
sudo -u aether-osquery /usr/lib/noc-osquery-agent/noc-osquery-agent check-config --config /etc/noc/agent.json
sudo -u aether-osquery /usr/lib/noc-osquery-agent/noc-osquery-agent selftest    --config /etc/noc/agent.json
sudo -u aether-osquery /usr/lib/noc-osquery-agent/noc-osquery-agent submit      --config /etc/noc/agent.json --sequence 1
```

**Installed evidence is the pair** of the `selftest` record and the server's
answers to:

```bash
GET /osquery/agent/submissions?host_key=<host>        # sequence 1 consumed, no gap
GET /osquery/hosts/<id>/state?pack_id=<pack>&fresh_seconds=86400
```

A `value` state with rows is the host reporting real data. A `missing` state is
the query having run and matched nothing — also a real report. An `error` state
is a real report about a broken query and is **not** evidence the host lacks the
fact.

## TEL-024 — Zeek sensor

```bash
# On the sensor host ----------------------------------------------------------
make sensor SENSOR_VERSION=0.1.0
./bin/noc-zeek-sensor generate-key --out /etc/aether-zeek-sensor/sensor.key

# Operator, once -------------------------------------------------------------
#   1. enroll the sensor with its reviewed script set and visibility paths  POST /zeek/sensors
#   2. enroll the public key                                              POST /zeek/sensor-keys

# On the sensor host ---------------------------------------------------------
sudo -u aether-zeek-sensor .../noc-zeek-sensor check-config --config sensor.json
sudo -u aether-zeek-sensor .../noc-zeek-sensor capture      --config sensor.json   # inspect "excluded"
sudo -u aether-zeek-sensor .../noc-zeek-sensor selftest     --config sensor.json
sudo -u aether-zeek-sensor .../noc-zeek-sensor submit       --config sensor.json --sequence 1
```

**Installed evidence is the pair** of the `selftest` record and:

```bash
GET /zeek/sensor-submissions?sensor_key=<sensor>       # sequence 1 consumed, no gap
GET /zeek/runs/<id>/projection                          # what the run actually observed
GET /zeek/correlation?deployment=<deployment>           # who observed what
```

Check `excluded` from `capture` **before** interpreting an empty projection: a
capture that dropped records is marked `truncated` and deliberately excluded from
correlation.

## Rules that apply to both

1. **One key, one identity.** A key never creates a host or sensor; enroll first.
   A refused key enrollment is not a transport problem.
2. **Never reuse a sequence.** A gap is refused, not skipped. If a submission
   fails, restart from the next unconsumed sequence; the agent stops rather than
   advancing past it.
3. **Never hand an agent an operator credential.** Both routes authenticate the
   signature over TLS 1.3. A session cookie on an agent is a defect, not a
   workaround.
4. **A refused submission is not a fact about the network.** It means the
   submission was refused. Only a retained run is evidence of what was observed.
5. **Rotate by enrolling a new key id** and pinning the configuration to it. A lost
   key means a new key id, never a re-used one.
6. **Backdate nothing.** Envelopes expire in 300 seconds; the agent signs its own
   clock and a future-dated envelope is refused.

## Filing the evidence

Record in `task.md` for the relevant task: the `selftest` digest, the host/sensor
identity, the accepted sequence numbers, the projection or state actually
returned, and anything the projection or correlation reported as excluded. Then
set `Qualification` from `UNQUALIFIED` to the exact scope the evidence supports —
never wider.
