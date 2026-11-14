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


def parse_go_output(raw):
    """Go test may split one log line across multiple JSON output events."""
    outcomes, streams, details, diagnostic, errors = {}, {}, [], [], []
    for line in raw.splitlines():
        try:
            event = json.loads(line)
        except (ValueError, UnicodeDecodeError):
            continue
        name, action = event.get("Test"), event.get("Action")
        if name and action in ("pass", "fail", "skip"):
            outcomes[name] = action
        if name and action == "output":
            streams.setdefault(name, []).append(event.get("Output", ""))
    prefixes = ("IPFIX_PILOT_EVIDENCE ", "NETWORK_PILOT_EVIDENCE ",
                "SENTINEL_ENROLLED_LOG_EVIDENCE ", "SENTINEL_RENEWAL_EVIDENCE ",
                "SENTINEL_LOG_RECEIPT_EVIDENCE ", "SENTINEL_EXPIRY_EVIDENCE ")
    for chunks in streams.values():
        for line in "".join(chunks).splitlines():
            message = line.strip()
            prefix = next((p for p in prefixes if p in message), None)
            if prefix:
                try:
                    evidence = json.loads(message.split(prefix, 1)[1])
                    if not isinstance(evidence, dict):
                        raise ValueError("evidence must be an object")
                    details.append(evidence)
                except ValueError:
                    errors.append("malformed pilot evidence")
            elif message:
                diagnostic.append(message)
    return outcomes, details, diagnostic, errors


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", action="store_true")
    parser.add_argument("--scenario", choices=("ipfix", "sentinel-logs", "sentinel-enrolled-logs", "sentinel-renewal", "sentinel-expiry", "network-metadata", "network-real-store"), default="ipfix")
    parser.add_argument("--records", type=Path)
    parser.add_argument("--race", action="store_true")
    parser.add_argument("--evidence", type=Path, required=True)
    args = parser.parse_args()
    if args.scenario in ("network-metadata", "network-real-store") and (args.records is None or not args.records.is_file()):
        parser.error("--records with original native-data.json is required")
    tests = ["TestSentinelRenewalPostgresVictoriaStoresCrashReplay"] if args.scenario=="sentinel-renewal" else ["TestNetworkMetadataInstalledPilot"] if args.scenario == "network-metadata" else ["TestSentinelEnrolledLogsPostgresVictoriaLogsCrashReplay"] if args.scenario=="sentinel-enrolled-logs" else LOG_TESTS if args.scenario == "sentinel-logs" else TESTS
    if args.scenario == "sentinel-expiry":
        tests = ["TestSentinelExpiryPostgresAutomaticPendingRecovery", "TestSentinelExpiryPostgresLostIssuanceRetainsBacklog", "TestSentinelExpiryPostgresApprovedLostIssuanceRecovery"]
    if args.scenario == "network-real-store":
        tests = ["TestNetworkMetadataRealStoreConsoleRecovery"]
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
    if args.scenario in ("sentinel-enrolled-logs", "sentinel-renewal"):
        vl_binary=Path(os.environ.get("NOC_TEST_VICTORIALOGS_BINARY", ""))
        if not vl_binary.is_absolute() or not vl_binary.is_file():
            parser.error("explicit NOC_TEST_VICTORIALOGS_BINARY required")
        record.update(format="sentinel-enrolled-log-live-v1",limitations=[
            "Actual native child daemon, TLS1.3/mTLS API test server, non-owner PostgreSQL and isolated VictoriaLogs",
            "API runs in a test process; installed direct listener/reverse proxy and production OIDC are unqualified",
            "Two SIGKILLs and lost replies; no power/full-disk/host-loss/fleet/resource/release qualification",
            "Fixture reviewers are not independent human commissioning"])
        if args.scenario == "sentinel-renewal":
            vm_binary=Path(os.environ.get("NOC_TEST_SENTINEL_VM_BINARY", ""))
            if not vm_binary.is_absolute() or not vm_binary.is_file():
                parser.error("explicit NOC_TEST_SENTINEL_VM_BINARY required")
            record.update(format="sentinel-renewal-live-v1",victoriametrics_binary_sha256=hashlib.sha256(vm_binary.read_bytes()).hexdigest())
            record["limitations"].append("Ordinary renewal and persisted pending recovery only; expired unissued/compromise/CA-change and multi-store restore remain unqualified")
    if args.scenario == "network-real-store":
        vl_binary = Path(os.environ.get("NOC_TEST_VICTORIALOGS_BINARY", ""))
        if not vl_binary.is_absolute() or not vl_binary.is_file():
            parser.error("explicit NOC_TEST_VICTORIALOGS_BINARY required")
        if not (ROOT / "frontend/dist/index.html").is_file() or not (ROOT / "frontend/scripts/live-network.mjs").is_file():
            parser.error("build frontend/dist and retain frontend/scripts/live-network.mjs first")
        record.update(format="sec503-network-real-store-v1", limitations=[
            "Retained original offline dataset; no live sensor/device/loss qualification",
            "Actual bounded authenticated loopback VictoriaLogs and non-owner PostgreSQL",
            "Built React console and real HTTPS API with ephemeral certificate key pinned in Chromium",
            "Two index SIGKILLs and graceful API/pool/journal reopen; no host/power/full-disk/HA proof",
            "Fixture operator sessions; independent human exercise/commissioning remains pending"],
            victorialogs_binary_sha256=hashlib.sha256(vl_binary.read_bytes()).hexdigest(),
            frontend_sha256={str(p.relative_to(ROOT)): hashlib.sha256(p.read_bytes()).hexdigest()
                for p in sorted((ROOT / "frontend/dist").rglob("*")) if p.is_file()},
            browser_script_sha256=hashlib.sha256((ROOT / "frontend/scripts/live-network.mjs").read_bytes()).hexdigest())
    if args.scenario == "sentinel-expiry":
        vm_binary = Path(os.environ.get("NOC_TEST_SENTINEL_VM_BINARY", ""))
        if not vm_binary.is_absolute() or not vm_binary.is_file():
            parser.error("explicit NOC_TEST_SENTINEL_VM_BINARY required")
        record.update(format="sentinel-expiry-live-v1", victoriametrics_binary_sha256=hashlib.sha256(vm_binary.read_bytes()).hexdigest(), limitations=[
            "Separate native daemon, TLS1.3/HTTP2 test API, non-owner PostgreSQL and isolated actual VictoriaMetrics",
            "Initial issuance clock is backdated only to obtain a genuinely near-expiry signed leaf; all later expiry/auth/SQL/scheduling use real clocks",
            "Activation outage and lost issuance; no production IdP/proxy, fleet, full-disk, host-loss, package or coordinated restore qualification"])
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
            if args.scenario in ("network-metadata", "network-real-store"):
                env["NOC_NETWORK_NATIVE_DATA"] = str(args.records.resolve())
                record["native_dataset_sha256"] = hashlib.sha256(args.records.read_bytes()).hexdigest()
                record["limitations"] = ["Original offline PCAP; no live network visibility or loss qualification", "Native metadata ingestion uses HTTPS, encrypted canonical originals and non-owner PostgreSQL", "Native originals are retained separately in the pilot manifest; no packet storage in the product", "Index backend is a test double; production identity/capacity/recovery remain unqualified"]
                if args.scenario == "network-real-store":
                    record["limitations"] = [
                        "Retained original offline dataset; no live sensor/device/loss qualification",
                        "Actual bounded authenticated loopback VictoriaLogs and non-owner PostgreSQL",
                        "Built React console with real HTTPS API; ephemeral certificate key pinned in Chromium",
                        "Two index SIGKILLs and graceful API/pool/journal reopen; no host/power/full-disk/HA proof",
                        "Fixture sessions; independent human exercise/commissioning remains pending"]
                    env.update(NOC_NETWORK_REAL_STORE="disposable-lab",
                        NOC_NETWORK_FRONTEND_DIR=str(ROOT / "frontend/dist"),
                        NOC_NETWORK_BROWSER_SCRIPT=str(ROOT / "frontend/scripts/live-network.mjs"),
                        NOC_NETWORK_ARTIFACT_DIR=str(output.with_suffix("")),
                        NOC_NODE=env.get("NOC_NODE", "/home/maverick/.nvm/versions/node/v24.16.0/bin/node"))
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
                    if args.scenario in ("sentinel-logs", "sentinel-enrolled-logs", "sentinel-renewal", "sentinel-expiry"):
                        native=args.scenario in ("sentinel-enrolled-logs", "sentinel-renewal", "sentinel-expiry")
                        binary = temporary / ("aether-sentinel" if native else "noc-log-collector")
                        invoke([go, "build", "-p=2", "-o", str(binary), "./cmd/aether-sentinel" if native else "./cmd/noc-log-collector"],
                               env=env, cwd=ROOT / "backend", timeout=180)
                        if native:
                            env.update(NOC_TEST_SENTINEL_LOGS="disposable-lab",NOC_TEST_SENTINEL_LOG_BINARY=str(binary))
                            if args.scenario == "sentinel-renewal":
                                env["NOC_TEST_SENTINEL_RENEWAL"]="disposable-lab"
                            if args.scenario == "sentinel-expiry":
                                env["NOC_TEST_SENTINEL_EXPIRY"] = "disposable-lab"
                        else:
                            env.update(NOC_LOG_COLLECTOR_LIVE="disposable-lab", NOC_TEST_LOG_COLLECTOR_BINARY=str(binary))
                        record["collector_binary_sha256"] = hashlib.sha256(binary.read_bytes()).hexdigest()
                    command = [go, "test", "-p=2", "-json", "./internal/platform", "-run",
                               "^(" + "|".join(tests) + ")$", "-count=1", "-timeout=3m"]
                    if args.race:
                        command.insert(2, "-race")
                    result = run_owned(command, cwd=ROOT / "backend", env=env, timeout=240)
                    event_file = output.with_name(output.name + ".go.jsonl")
                    event_file.parent.mkdir(parents=True, exist_ok=True)
                    with event_file.open("xb") as stream:
                        stream.write(result.stdout + b"\n" + result.stderr)
                    record.update(go_command=command, go_working_directory=str(ROOT / "backend"),
                                  go_event_file=str(event_file),
                                  go_event_sha256=hashlib.sha256(event_file.read_bytes()).hexdigest())
                    outcomes, details, diagnostic, evidence_errors = parse_go_output(result.stdout)
                    record["evidence_errors"] = evidence_errors
                    record.update(go_exit_code=result.returncode, go_timed_out=result.timed_out,
                                  race_enabled=args.race, test_outcomes=outcomes, pilot_evidence=details)
                    passed = result.returncode == 0 and all(outcomes.get(n) == "pass" for n in tests) and bool(details) and not evidence_errors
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
    if args.scenario == "network-real-store":
        record["frontend_unchanged"] = record["frontend_sha256"] == {
            str(p.relative_to(ROOT)): hashlib.sha256(p.read_bytes()).hexdigest()
            for p in sorted((ROOT / "frontend/dist").rglob("*")) if p.is_file()}
        record["browser_script_unchanged"] = record["browser_script_sha256"] == hashlib.sha256((ROOT / "frontend/scripts/live-network.mjs").read_bytes()).hexdigest()
        record["index_binary_unchanged"] = record["victorialogs_binary_sha256"] == hashlib.sha256(vl_binary.read_bytes()).hexdigest()
        passed = passed and record["frontend_unchanged"] and record["browser_script_unchanged"] and record["index_binary_unchanged"]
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

