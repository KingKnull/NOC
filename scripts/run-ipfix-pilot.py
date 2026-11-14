#!/usr/bin/env python3
"""Run original IPFIX and localhost DNS/HTTPS scenarios in an isolated lab.

Requires --run. Creates a disposable loopback PostgreSQL 17 cluster and child
Telegraf collectors; does not change installed services or application data.
"""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
TESTS = ["TestFlowIPFIXInstalledPilot", "TestServiceProbeInstalledTelegrafContract"]
LOG_TESTS = ["TestSentinelLogPostgresDurableReceipts"]


def manifest():
    paths = [*ROOT.glob("backend/**/*.go"), *ROOT.glob("backend/db/**/*.sql"),
             ROOT / "backend/go.mod", ROOT / "backend/go.sum", Path(__file__)]
    return {str(p.relative_to(ROOT)): hashlib.sha256(p.read_bytes()).hexdigest()
            for p in sorted(paths) if p.is_file()}


def run_owned(command, env=None, timeout=30, cwd=None):
    """Bound the owned process group and reap its leader, including timeouts."""
    process = subprocess.Popen(command, env=env, cwd=cwd, stdout=subprocess.PIPE,
                               stderr=subprocess.PIPE, start_new_session=True)
    timed_out = False
    try:
        stdout, stderr = process.communicate(timeout=timeout)
    except subprocess.TimeoutExpired:
        timed_out = True
        try:
            os.killpg(process.pid, signal.SIGTERM)
        except ProcessLookupError:
            pass
        try:
            stdout, stderr = process.communicate(timeout=5)
        except subprocess.TimeoutExpired:
            try:
                os.killpg(process.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            stdout, stderr = process.communicate(timeout=10)
    result = subprocess.CompletedProcess(command, 124 if timed_out else process.returncode,
                                         stdout, stderr)
    result.timed_out = timed_out
    return result


def invoke(command, env=None, timeout=30, cwd=None):
    result = run_owned(command, env=env, timeout=timeout, cwd=cwd)
    if result.returncode:
        raise RuntimeError("lab operation failed: " + Path(command[0]).name)
    return result.stdout


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", action="store_true")
    parser.add_argument("--scenario", choices=("ipfix", "sentinel-logs", "sentinel-enrolled-logs", "network-metadata"), default="ipfix")
    parser.add_argument("--records", type=Path)
    parser.add_argument("--race", action="store_true")
    parser.add_argument("--evidence", type=Path, required=True)
    args = parser.parse_args()
    if args.scenario == "network-metadata" and (args.records is None or not args.records.is_file()):
        parser.error("--records with original native-data.json is required")
    tests = ["TestNetworkMetadataInstalledPilot"] if args.scenario == "network-metadata" else ["TestSentinelEnrolledLogsPostgresVictoriaLogsCrashReplay"] if args.scenario=="sentinel-enrolled-logs" else LOG_TESTS if args.scenario == "sentinel-logs" else TESTS
    if not args.run or os.geteuid() == 0:
        parser.error("--run and an ordinary non-root user are required")
    output = args.evidence.resolve()
    if output.exists():
        parser.error("choose a new evidence filename")
    pg = Path(os.environ.get("NOC_PG_BIN", "/usr/lib/postgresql/17/bin"))
    go = os.environ.get("NOC_GO", "/home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go")
    if not (pg / "initdb").is_file() or not Path(go).is_file():
        parser.error("PostgreSQL 17 and a supported Go executable are required")
    record = {"format": "sec503-local-pilot-v1", "started_at": datetime.now(timezone.utc).isoformat(),
              "required_tests": tests, "scenario": args.scenario, "source_sha256": manifest(), "production_ready": False,
              "cleanup_complete": False, "limitations": [
                  "Original synthetic exporter; no device model/firmware qualification",
                  "UDP loss, header sequence/export clocks and real sampling remain unverified",
                  "IPFIX domain/template fields repeat fixture declarations; header binding is unverified",
                  "Native flow ingress uses TLS and non-owner PostgreSQL; numeric store is a test double",
                  "DNS/HTTPS contract uses localhost fixtures and file output, not deployed end-to-end monitoring",
                  "Test identities exercise separation of duties, not independent human acceptance",
                  "Bounded 5000 retained flow records per collector; no production retention/capacity claim"]}
    if args.scenario == "sentinel-logs":
        record.update(format="sentinel-log-live-receipts-v1", limitations=[
            "Native log daemon and real API over TLS with non-owner PostgreSQL and local encrypted originals",
            "Indexing backend is a test double; VictoriaLogs visibility is unqualified",
            "Separate fixture reviewers are not independent human commissioning or production OIDC",
            "No enrolled mTLS identity, power-loss/full-disk/host-loss or production release qualification"])
    if args.scenario == "sentinel-enrolled-logs":
        vl_binary=Path(os.environ.get("NOC_TEST_VICTORIALOGS_BINARY", ""))
        if not vl_binary.is_absolute() or not vl_binary.is_file():
            parser.error("explicit NOC_TEST_VICTORIALOGS_BINARY required")
        record.update(format="sentinel-enrolled-log-live-v1",limitations=[
            "Actual native child daemon, TLS1.3/mTLS API test server, non-owner PostgreSQL and isolated VictoriaLogs",
            "API runs in a test process; installed direct listener/reverse proxy and production OIDC are unqualified",
            "Two SIGKILLs and lost replies; no power/full-disk/host-loss/fleet/resource/release qualification",
            "Fixture reviewers are not independent human commissioning"])
    errors, passed = [], False
    process = None
    previous_umask = os.umask(0o077)
    try:
        with tempfile.TemporaryDirectory(prefix="noc-ipfix-pilot-") as directory:
            temporary = Path(directory)
            data, sock, secret = temporary / "pg", temporary / "socket", temporary / "password"
            sock.mkdir(mode=0o700)
            secret.write_text(secrets.token_hex(32) + "\n")
            invoke([str(pg / "initdb"), "-D", str(data), "-U", "noc_lab_admin",
                    "--auth=scram-sha-256", "--pwfile=" + str(secret),
                    "--no-locale", "--encoding=UTF8"])
            with socket.socket() as listener:
                listener.bind(("127.0.0.1", 0))
                port = listener.getsockname()[1]
            env = dict(os.environ)
            for key in ["PGDATABASE", "PGHOST", "PGHOSTADDR", "PGPORT", "PGUSER", "PGSERVICE", "PGSERVICEFILE"]:
                env.pop(key, None)
            env.update(PGPASSWORD=secret.read_text().strip(), GOCACHE=env.get("GOCACHE", "/tmp/noc-ipfix-pilot-go-cache"),
                       GOTOOLCHAIN="local", NOC_IPFIX_PILOT_TEST="disposable-lab",
                       NOC_SERVICE_PROBE_INSTALLED_TEST="1",
                       NOC_TEST_ADMIN_URL=f"postgres://noc_lab_admin@127.0.0.1:{port}/noc_acceptance_lab?sslmode=disable&connect_timeout=5")
            if args.scenario == "network-metadata":
                env["NOC_NETWORK_NATIVE_DATA"] = str(args.records.resolve())
                record["native_dataset_sha256"] = hashlib.sha256(args.records.read_bytes()).hexdigest()
                record["limitations"] = ["Original offline PCAP; no live network visibility or loss qualification", "Native metadata ingestion uses HTTPS, encrypted canonical originals and non-owner PostgreSQL", "Native originals are retained separately in the pilot manifest; no packet storage in the product", "Index backend is a test double; production identity/capacity/recovery remain unqualified"]
            with (temporary / "postgres.log").open("wb") as log:
                process = subprocess.Popen([str(pg / "postgres"), "-D", str(data), "-h", "127.0.0.1",
                                            "-p", str(port), "-k", ""], stdout=log, stderr=log)
                try:
                    deadline = time.monotonic() + 20
                    while subprocess.run([str(pg / "pg_isready"), "-h", "127.0.0.1", "-p", str(port)],
                                         stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=3).returncode:
                        if process.poll() is not None or time.monotonic() >= deadline:
                            raise RuntimeError("temporary PostgreSQL readiness failed")
                        time.sleep(0.2)
                    invoke([str(pg / "createdb"), "-h", "127.0.0.1", "-p", str(port),
                            "-U", "noc_lab_admin", "noc_acceptance_lab"], env=env)
                    if args.scenario in ("sentinel-logs", "sentinel-enrolled-logs"):
                        native=args.scenario=="sentinel-enrolled-logs"
                        binary = temporary / ("aether-sentinel" if native else "noc-log-collector")
                        invoke([go, "build", "-p=2", "-o", str(binary), "./cmd/aether-sentinel" if native else "./cmd/noc-log-collector"],
                               env=env, cwd=ROOT / "backend", timeout=180)
                        if native:
                            env.update(NOC_TEST_SENTINEL_LOGS="disposable-lab",NOC_TEST_SENTINEL_LOG_BINARY=str(binary))
                        else:
                            env.update(NOC_LOG_COLLECTOR_LIVE="disposable-lab", NOC_TEST_LOG_COLLECTOR_BINARY=str(binary))
                        record["collector_binary_sha256"] = hashlib.sha256(binary.read_bytes()).hexdigest()
                    command = [go, "test", "-p=2", "-json", "./internal/platform", "-run",
                               "^(" + "|".join(tests) + ")$", "-count=1", "-timeout=3m"]
                    if args.race:
                        command.insert(2, "-race")
                    result = run_owned(command, cwd=ROOT / "backend", env=env, timeout=240)
                    outcomes, details, diagnostic = {}, [], []
                    for line in result.stdout.splitlines():
                        try:
                            event = json.loads(line)
                        except (ValueError, UnicodeDecodeError):
                            continue
                        name, action = event.get("Test"), event.get("Action")
                        if name and action in ("pass", "fail", "skip"):
                            outcomes[name] = action
                        if name and action == "output":
                            message = event.get("Output", "").strip()
                            if "IPFIX_PILOT_EVIDENCE " in message:
                                details.append(json.loads(message.split("IPFIX_PILOT_EVIDENCE ", 1)[1]))
                            elif "NETWORK_PILOT_EVIDENCE " in message:
                                details.append(json.loads(message.split("NETWORK_PILOT_EVIDENCE ", 1)[1]))
                            elif "SENTINEL_ENROLLED_LOG_EVIDENCE " in message:
                                details.append(json.loads(message.split("SENTINEL_ENROLLED_LOG_EVIDENCE ", 1)[1]))
                            elif "SENTINEL_LOG_RECEIPT_EVIDENCE " in message:
                                details.append(json.loads(message.split("SENTINEL_LOG_RECEIPT_EVIDENCE ", 1)[1]))
                            elif message:
                                diagnostic.append(message)
                    record.update(go_exit_code=result.returncode, go_timed_out=result.timed_out,
                                  race_enabled=args.race, test_outcomes=outcomes, pilot_evidence=details)
                    passed = result.returncode == 0 and all(outcomes.get(n) == "pass" for n in tests) and bool(details)
                    if not passed:
                        private = output.with_name(output.name + ".private.log")
                        private.parent.mkdir(parents=True, exist_ok=True)
                        with private.open("xb") as stream:
                            stream.write(result.stdout + b"\n" + result.stderr)
                        record["diagnostic_file"] = str(private)
                finally:
                    if process.poll() is None:
                        try:
                            invoke([str(pg / "pg_ctl"), "-D", str(data), "-m", "fast",
                                    "-w", "-t", "10", "stop"], timeout=15)
                        except (RuntimeError, subprocess.TimeoutExpired):
                            process.kill()
                            errors.append("temporary PostgreSQL required forced termination")
                    process.wait(timeout=10)
                    if not passed:
                        private = output.with_name(output.name + ".postgres.private.log")
                        private.parent.mkdir(parents=True, exist_ok=True)
                        with private.open("xb") as stream:
                            stream.write((temporary / "postgres.log").read_bytes())
                        record["postgres_diagnostic_file"] = str(private)
    except (OSError, RuntimeError, subprocess.TimeoutExpired) as error:
        record["failure"] = str(error)
    finally:
        os.umask(previous_umask)
    record.update(source_unchanged=record["source_sha256"] == manifest(), cleanup_complete=not errors,
                  cleanup_errors=errors, finished_at=datetime.now(timezone.utc).isoformat())
    record["pilot_passed"] = passed and not errors and record["source_unchanged"]
    output.parent.mkdir(parents=True, exist_ok=True)
    with output.open("x") as stream:
        json.dump(record, stream, indent=2)
        stream.write("\n")
    print(json.dumps({"pilot_passed": record["pilot_passed"], "cleanup_complete": record["cleanup_complete"],
                      "production_ready": False, "evidence": str(output)}))
    return 0 if record["pilot_passed"] else 1


if __name__ == "__main__":
    raise SystemExit(main())

