#!/usr/bin/env python3
"""Offline BGL prefix benchmark. No network, deployment secrets or live stores.

Protocol: docs/plans/LOG-ANOMALY-COMPLETION.md. Use a NEW private output folder.
The publisher's label is retained in the local staging DB, never detector events.
"""
import argparse
from collections import Counter
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import sqlite3
import stat
import subprocess
import uuid
import zipfile

REVISION = "dd61d0952749ee7963bde24220d1be5ede023033"
ARCHIVE_SHA256 = "d67fd82a711aea0157a9b83175892c6ee60e384a2ddf5bc51f39118453816da8"
ARCHIVE_MD5 = "4452953c470f2d95fcb32d5f6e733f7a"
WINDOW = 300
DAY = 86400
MAX_EVENTS = 50000
MAX_BYTES = 32 << 20
WORKSPACE = "10000000-0000-4000-8000-000000000099"
SOURCE = "12000000-0000-4000-8000-000000000099"
SITE = "public-benchmark-bgl"


def encode(value):
    return json.dumps(value, ensure_ascii=True, separators=(",", ":")).encode()


def digest(path, algorithm="sha256"):
    result = hashlib.new(algorithm)
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1 << 20), b""):
            result.update(chunk)
    return result.hexdigest()


def stamp(seconds):
    return datetime.fromtimestamp(seconds, timezone.utc).isoformat().replace("+00:00", "Z")


def parse_line(raw):
    if len(raw) > 65536 or not raw.endswith(b"\n"):
        raise ValueError("oversized or unterminated BGL record")
    label, separator, body = raw.rstrip(b"\r\n").partition(b" ")
    parts = body.decode("utf-8", errors="strict").split(maxsplit=8)
    if len(parts) == 8:
        # The published corpus includes valid headers with empty content.
        parts.append("")
    if not separator or len(parts) != 9 or not label or not parts[0].isdigit():
        raise ValueError("invalid BGL record layout")
    timestamp = int(parts[0])
    if not 0 < timestamp < 2147483647:
        raise ValueError("BGL timestamp outside declared bounds")
    return timestamp, label != b"-", body, parts


def event_from_row(row, archive_hash):
    line, seconds, body = row
    parts = body.decode("utf-8").split(maxsplit=8)
    if len(parts) == 8:
        parts.append("")
    return {
        "event_id": str(uuid.uuid5(uuid.NAMESPACE_URL, f"loghub-bgl:{archive_hash}:{line}")),
        "workspace_id": WORKSPACE, "site": SITE,
        "timestamp": stamp(seconds), "received_timestamp": stamp(seconds),
        "source_id": SOURCE, "source_name": "Loghub BGL public benchmark",
        "source_type": "loghub_bgl", "hostname": parts[2],
        "application": parts[6], "event_category": parts[6],
        "severity": parts[7].lower(), "message": parts[8],
        # This is the NON-LABEL body identity; original identity lives separately.
        "raw_sha256": hashlib.sha256(body).hexdigest(),
    }


def configuration(kind):
    return {"id": f"loghub-bgl-{kind}", "type": kind,
            "name": f"Loghub BGL frozen {kind} benchmark",
            "group_by": ["source_id"], "window_seconds": WINDOW,
            "threshold": 4 if kind == "frequency" else 3.5,
            "min_samples": 20, "learning_seconds": 8 * DAY, "enabled": True}


def cohort(training, cases, kind):
    return {"format": "noc/log-anomaly-cohort/v1", "dataset_source": "public_benchmark",
            "workspace_id": WORKSPACE, "site": SITE, "config": configuration(kind),
            "training": training, "cases": cases}


def case_shards(training, cases):
    """Greedy chronological shards; never split a bucket or inspect its label."""
    current, count = [], len(training["events"])
    size = len(encode(cohort(training, [], "frequency")))
    for case in cases:
        events, extra = len(case["window"]["events"]), len(encode(case)) + 1
        if count + events > MAX_EVENTS or size + extra > MAX_BYTES or len(current) == 128:
            if current:
                yield current
            current, count = [], len(training["events"])
            size = len(encode(cohort(training, [], "frequency")))
        if count + events > MAX_EVENTS or size + extra > MAX_BYTES:
            raise ValueError("indivisible case exceeds cohort budget")
        current.append(case)
        count += events
        size += extra
    if current:
        yield current


def write_new(path, raw):
    with path.open("xb") as stream:
        os.chmod(path, 0o600)
        stream.write(raw)


def run(args):
    os.umask(0o077)
    archive, binary, output = args.archive.resolve(), args.nocctl.resolve(), args.output.resolve()
    if not stat.S_ISREG(archive.stat().st_mode) or archive.stat().st_size != 57489019:
        raise ValueError("archive must match the pinned BGL.zip size")
    archive_hash = digest(archive)
    if archive_hash != ARCHIVE_SHA256 or digest(archive, "md5") != ARCHIVE_MD5:
        raise ValueError("archive checksum differs from pinned/publisher identities")
    # Exclusive folder prevents replacing any previous corpus, cohort or report.
    output.mkdir(mode=0o700)
    summary = {"format": "noc/loghub-bgl-benchmark/v1", "protocol": "first-full-day-then-seven-days/v1",
               "loghub_revision": REVISION, "zenodo_record": 8196385,
               "archive_sha256": archive_hash, "archive_md5": ARCHIVE_MD5,
               "archive_bytes": archive.stat().st_size, "binary_sha256": digest(binary),
               "runner_sha256": digest(Path(__file__)), "license": "CC-BY-4.0 (Zenodo record)",
               "source_url": "https://github.com/logpai/loghub", "detectors": {}, "shards": [],
               "excluded": [], "unclassified_unknown": [],
               "unsupported": {"statistical": "No normalized numeric measurement fields provided by this converter",
                               "behavioral": "No normalized user/authentication/IP journeys",
                               "sequence": "No reviewed sequence targets or matching normalized action/outcome data"}}
    write_new(output / "protocol.json", encode({**summary, "configs": [configuration(k) for k in ("volume", "frequency", "novelty")]}))
    with zipfile.ZipFile(archive) as bundle:
        members = bundle.infolist()
        if sorted(m.filename for m in members) != ["BGL.log", "README.md"] or len(members) != 2:
            raise ValueError("unexpected archive members")
        if sum(m.file_size for m in members) > 800 << 20 or bundle.getinfo("BGL.log").file_size != 743185031:
            raise ValueError("archive expanded size differs")
        write_new(output / "DATASET-README.md", bundle.read("README.md"))
        counts, full_hash, minimum, maximum, previous, reversed_times = Counter(), hashlib.sha256(), None, None, None, 0
        with bundle.open("BGL.log") as stream:
            while raw := stream.readline(65537):
                seconds, alert, _, _ = parse_line(raw)
                full_hash.update(raw)
                counts["lines"] += 1
                counts["alert_lines" if alert else "non_alert_lines"] += 1
                minimum = seconds if minimum is None else min(minimum, seconds)
                maximum = seconds if maximum is None else max(maximum, seconds)
                reversed_times += int(previous is not None and seconds < previous)
                previous = seconds
        summary["corpus"] = {**counts, "sha256": full_hash.hexdigest(), "minimum": stamp(minimum),
                             "maximum": stamp(maximum), "timestamp_reversals": reversed_times}
        train_from = (minimum // DAY + 1) * DAY
        train_to, test_to = train_from + DAY, train_from + 8 * DAY
        if maximum < test_to:
            raise ValueError("corpus does not cover the predeclared complete evaluation range")
        summary["selection"] = {"training_from": stamp(train_from), "training_to": stamp(train_to),
                                "test_from": stamp(train_to), "test_to": stamp(test_to), "window_seconds": WINDOW,
                                "receipt_assumption": "retrospective: received timestamp equals source Unix timestamp",
                                "label_rule": "nonempty window anomalous iff any publisher alert label; empty coverage unknown",
                                "training_normality": "unfiltered; includes publisher alert labels"}
        print(f"Archive verified: {counts['lines']} lines; staging predeclared chronological prefix", flush=True)
        db = sqlite3.connect(output / "selected.sqlite")
        db.execute("create table events(line integer primary key, seconds integer, alert integer, body blob)")
        selected = Counter()
        batch = []
        with bundle.open("BGL.log") as stream:
            line = 0
            while raw := stream.readline(65537):
                line += 1
                seconds, alert, body, _ = parse_line(raw)
                if train_from <= seconds < test_to:
                    batch.append((line, seconds, int(alert), body))
                    selected["training_events" if seconds < train_to else "test_events"] += 1
                    if alert:
                        selected["training_alerts" if seconds < train_to else "test_alerts"] += 1
                    if len(batch) == 1000:
                        db.executemany("insert into events values(?,?,?,?)", batch)
                        batch.clear()
        db.executemany("insert into events values(?,?,?,?)", batch)
        db.execute("create index events_seconds on events(seconds, line)")
        db.commit()
    summary["selection"].update(selected)
    if selected["training_events"] >= MAX_EVENTS:
        raise ValueError("predeclared training exceeds CLI event budget; no truncated evaluation allowed")

    def events(start, end):
        return [event_from_row(row, archive_hash) for row in db.execute(
            "select line,seconds,body from events where seconds>=? and seconds<? order by seconds,line", (start, end))]

    training = {"from": stamp(train_from), "to": stamp(train_to), "events": events(train_from, train_to)}
    if len(encode(cohort(training, [], "frequency"))) > MAX_BYTES:
        raise ValueError("predeclared training exceeds CLI byte budget")
    cases = []
    for start in range(train_to, test_to, WINDOW):
        count, alerts = db.execute("select count(*),coalesce(sum(alert),0) from events where seconds>=? and seconds<?", (start, start + WINDOW)).fetchone()
        identity = f"bgl-{start}"
        if count == 0:
            summary["unclassified_unknown"].append({"id": identity, "reason": "empty window: observation coverage unknown"})
            continue
        label = "anomalous" if alerts else "normal"
        item = {"id": identity, "label": label, "events": count, "alert_lines": alerts}
        if count + len(training["events"]) > MAX_EVENTS:
            summary["excluded"].append({**item, "reason": "indivisible complete bucket exceeds event budget"})
            continue
        case = {"id": identity, "label": label,
                "window": {"from": stamp(start), "to": stamp(start + WINDOW), "events": events(start, start + WINDOW)}}
        if len(encode(cohort(training, [case], "frequency"))) > MAX_BYTES:
            summary["excluded"].append({**item, "reason": "indivisible complete bucket exceeds byte budget"})
            continue
        cases.append(case)
    db.close()
    shards = list(case_shards(training, cases))
    for kind in ("volume", "frequency", "novelty"):
        totals, results = Counter(), []
        for index, shard in enumerate(shards):
            name = f"{kind}-{index:03d}"
            input_path, report_path = output / f"{name}-cohort.json", output / f"{name}-report.json"
            raw = encode(cohort(training, shard, kind))
            if len(raw) > MAX_BYTES:
                raise ValueError("serialized cohort exceeds budget")
            write_new(input_path, raw)
            input_hash = hashlib.sha256(raw).hexdigest()
            command = [str(binary), "log-anomaly-validate", "--input", str(input_path), "--output", str(report_path), "--expected-sha256", input_hash]
            process = subprocess.run(command, capture_output=True, text=True, timeout=45)
            write_new(output / f"{name}-command.json", encode({"command": command, "exit_code": process.returncode, "stdout": process.stdout, "stderr": process.stderr}))
            if process.returncode:
                summary["failure"] = {"shard": name, "exit_code": process.returncode}
                write_new(output / "summary.json", encode(summary))
                raise RuntimeError(f"CLI failed on {name}; retained command and partial summary")
            envelope = json.loads(report_path.read_text())
            if envelope["input_sha256"] != input_hash:
                raise ValueError("CLI input identity differs")
            report = envelope["report"]
            for key in ("true_positive", "true_negative", "false_positive", "false_negative", "unclassified"):
                totals[key] += report[key]
            results.extend(report["results"])
            summary["shards"].append({"name": name, "windows": len(shard), "input_sha256": input_hash,
                                      "cohort_sha256": report["cohort_sha256"], "config_sha256": report["config_sha256"],
                                      "report_sha256": digest(report_path), "model_version": report["model_version"]})
        normal = totals["true_negative"] + totals["false_positive"]
        anomalous = totals["true_positive"] + totals["false_negative"]
        tp, fp, fn = totals["true_positive"], totals["false_positive"], totals["false_negative"]
        summary["detectors"][kind] = {**totals, "classified": normal + anomalous, "labeled_windows": len(results),
            "false_positive_rate": totals["false_positive"] / normal if normal else None,
            "miss_rate": fn / anomalous if anomalous else None,
            "precision": tp / (tp + fp) if tp + fp else None,
            "recall": tp / anomalous if anomalous else None,
            "unclassified_by_label": dict(Counter(r["label"] for r in results if r["prediction"] == "unclassified")),
            "results": results}
        print(f"{kind}: TP={tp} TN={totals['true_negative']} FP={fp} FN={fn} abstentions={totals['unclassified']}", flush=True)
    summary["source_files"] = {path: digest(Path(path)) for path in (
        "backend/internal/logintel/anomaly_validation.go", "backend/internal/logintel/anomaly_detectors.go",
        "backend/internal/logintel/anomaly_stats.go", "backend/cmd/nocctl/log_anomaly_validation.go")}
    summary["selected_database_sha256"] = digest(output / "selected.sqlite")
    summary["qualification"] = "UNQUALIFIED: public prefix benchmark; no estate accuracy/capacity or production acceptance"
    summary["verification"] = "PASSED: pinned archive/parse/actual offline CLI execution; detector accuracy is measured, not an acceptance pass"
    write_new(output / "summary.json", encode(summary))
    print(f"Retained results: {output / 'summary.json'}", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--archive", required=True, type=Path)
    parser.add_argument("--nocctl", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path, help="New private folder; existing paths refused")
    run(parser.parse_args())
