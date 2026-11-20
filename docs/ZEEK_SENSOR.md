# The Zeek sensor agent (TEL-024)

`noc-zeek-sensor` reads the connection records a Zeek deployment **already wrote**
and submits them as one signed observation. It does not run Zeek, decode packets
or decide anything: the reviewed script set produced the records, and the platform
interprets them.

## What the sensor will not do

Governance rules from [ADR-045](decisions/OSQUERY_ZEEK_SCOPE.md), not
implementation conveniences:

- It will not read outside its declared visibility. Paths are declared in the
  configuration and must be a subset of the enrollment; a path the sensor was not
  enrolled to see is refused at startup.
- It will not silently shrink a capture. A record it cannot read, a record outside
  the window, and a counter that went backwards are all **excluded with a reason**,
  the observation is marked `truncated`, and the platform then excludes it from
  correlation rather than treating it as a complete hour.
- It will not report a counter it does not have. Zeek's `-` means *unavailable*,
  not zero; reading it as zero would understate a flow.
- It will not measure packet loss it cannot measure. The run receipt it submits
  always reports loss as `unknown`, because the sensor reads files and did not see
  the interface. Claiming zero would be a measurement it never made.
- It will not skip a sequence. A failed submission stops the sensor rather than
  advancing, because a skip is exactly the gap the platform refuses.

## Trust model

| Question | Answer |
| --- | --- |
| What authorizes a submission? | The sensor's Ed25519 signature, verified against an **enrolled** public key |
| What protects it in transit? | TLS 1.3 or newer; the route refuses plain HTTP before evaluating any proof |
| Does the sensor hold an operator credential? | No. Never give it one |
| What does the signature cover? | The **deployment** and the **script-set revision and hash** — exactly what a sensor must not change about itself mid-run |
| Can a sensor enroll itself? | No. The signed route can only submit evidence, never enroll, retire or read |

## Installing

```bash
make sensor SENSOR_VERSION=0.1.0        # -> bin/noc-zeek-sensor, version stamped
./bin/noc-zeek-sensor version
```

On the host: binary at `/usr/lib/aether-zeek-sensor/`, configuration at
`/etc/aether-zeek-sensor/sensor.json`, unit
`deployment/noc-zeek-sensor.service`. The unit runs unprivileged with an **empty
capability set** — the sensor needs no packet capture of its own, because an agent
able to sniff could see more than its enrollment declared, and an agent able to run
Zeek could change what the reviewed script set produced. Mount the Zeek log
directory read-only.

## Configuration

```json
{
  "schema_version": 1,
  "server_url": "https://noc.example.internal",
  "workspace_id": "10000000-0000-4000-8000-000000000001",
  "sensor_key": "sensor-1",
  "key_id": "sensor-1-key-1",
  "private_key_file": "/etc/aether-zeek-sensor/sensor.key",
  "deployment": "prod-core",
  "script_hash": "…64 hex characters…",
  "log_path": "/var/log/zeek/conn.log",
  "paths": ["core-a:eth1"],
  "capture_seconds": 600,
  "interval_seconds": 300
}
```

The configuration file and the private key must **not** be group- or
world-readable; the sensor refuses to start otherwise. `deployment` and
`script_hash` must match the enrollment exactly — the server re-checks them, so a
stale configuration is refused rather than silently collected under a different
revision.

## Enrolling a sensor

```bash
# 0. On the host: create the key. Only the printed public key leaves the host.
./noc-zeek-sensor generate-key --out /etc/aether-zeek-sensor/sensor.key

# 1. Enroll the sensor (operator, engineer session) — with its script set and paths.
curl -X POST "$NOC/api/v1/workspaces/$WS/zeek/sensors" … \
  -d '{"sensor_key":"sensor-1","name":"Core tap","site":"Core","deployment":"prod-core",
       "engine_version":"9.0.1","mode":"passive","scripts":[…],"paths":["core-a:eth1"],
       "reason":"Core tap enrollment"}'

# 2. Enroll the public half of the sensor's key.
curl -X POST "$NOC/api/v1/workspaces/$WS/zeek/sensor-keys" … \
  -d '{"sensor_key":"sensor-1","key_id":"sensor-1-key-1","public_key":"…base64…","reason":"Core tap key"}'
```

A key never creates a sensor: enrollment comes first. One public key authorizes
exactly one sensor, and retirement is terminal.

## Commands

| Command | What it does |
| --- | --- |
| `version` | Machine-readable build identity |
| `generate-key --out F` | Writes an Ed25519 key at mode `0600` and prints **only** the public half. Refuses to overwrite |
| `check-config --config F` | Validates the configuration and prints what it will do. Reads no logs |
| `capture --config F` | Builds one observation and prints it with the exclusions. Submits nothing |
| `selftest --config F` | Exercises configuration, key, capture and envelope sealing, and emits one digest-sealed record. **Proves only the local path** — see [installed evidence](INSTALLED_EVIDENCE.md). Submits nothing |
| `submit --config F --sequence N` | One capture, sealed and submitted |
| `run --config F [--sequence N]` | Capture-and-submit on the declared interval until interrupted |

Exit codes: `0` success, `1` a failure the operator must see (invalid config or
key, unreadable log, refused submission), `2` a usage error.

## Reading the result

```bash
# What one sensor actually delivered, and where it lost packets.
curl "$NOC/api/v1/workspaces/$WS/zeek/runs/{id}/projection" …

# What the sensor stream shows was accepted, and where a sequence is missing.
curl "$NOC/api/v1/workspaces/$WS/zeek/sensor-submissions?sensor_key=sensor-1" …

# What the retained evidence supports across sensors.
curl "$NOC/api/v1/workspaces/$WS/zeek/correlation?deployment=prod-core" …
```

## Operating notes

- **An empty correlation is not "no traffic".** It means nothing was observed in
  that window by the sensors that reported. Silence is never coverage.
- **One sensor is not agreement.** A flow seen by one sensor is reported as one
  sighting; correlation counts sensors, not UIDs.
- **A `truncated` observation is deliberately excluded from correlation.** Check
  the `capture` command's `excluded` map before assuming a quiet hour.
- Monitor the exit code: the sensor exits non-zero rather than dropping a capture.
- Rotate by enrolling a new key id and pinning the configuration to it.
