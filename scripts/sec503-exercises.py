#!/usr/bin/env python3
"""Generate and score original operator exercises from the offline native pilot."""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re


def expected(data):
    zeek = [e["record"] for e in data["records"]["zeek"]]
    alerts = [e["record"] for e in data["records"]["suricata"] if e["record"]["kind"] == "alert"]
    missing = next(r for r in zeek if r["kind"] == "dns" and r["fields"]["query"] == "missing.atlas.test")
    tls = next(r for r in zeek if r["kind"] == "tls")
    connections = sorted([r for r in zeek if r["kind"] == "conn" and r["protocol"] == "tcp" and r["dst_port"] == "80"], key=lambda r:r["observed_at"])
    history = sorted(int(r["fields"]["orig_bytes"]) for r in connections[:-1])
    return {"missing_dns_rcode": missing["fields"]["rcode"], "tls_server_name": tls["fields"]["server_name"],
            "join_scope": ["source", "sensor", "analysis_run", "tuple", "time"],
            "production_visibility_proven": False, "encrypted_tls_payload_available": False,
            "baseline_history_records": len(history), "baseline_median_bytes": str(history[(len(history)-1)//2]),
            "baseline_p95_bytes": str(history[(95*len(history)+99)//100-1]),
            "signature_id": alerts[0]["fields"]["signature_id"], "finding_disposition": "benign",
            "finding_lifecycle": ["acknowledge", "assign", "investigate", "link-incident", "disposition", "close"],
            "source_silence_closes_finding": False, "dns_proves_expected_address": False}


QUESTIONS = {
    "missing_dns_rcode": "Inspect the missing.atlas.test DNS record. Which response code was observed?",
    "tls_server_name": "Which server name appears in the TLS metadata?",
    "join_scope": "List all five namespaces/evidence dimensions required for a connection metadata association.",
    "production_visibility_proven": "Does this offline capture establish production packet visibility? (boolean)",
    "encrypted_tls_payload_available": "Does the TLS metadata expose encrypted application payload? (boolean)",
    "baseline_history_records": "For the latest TCP/80 connection, how many strictly earlier comparable origin-byte records exist?",
    "baseline_median_bytes": "Calculate their nearest-rank median origin bytes; answer as an exact decimal string.",
    "baseline_p95_bytes": "Calculate their nearest-rank P95 origin bytes; answer as an exact decimal string.",
    "signature_id": "Which signature matched the original benign HTTP marker? Answer as a decimal string.",
    "finding_disposition": "The packet/rule generator documents a benign offline marker. What reviewed disposition applies to this exercise?",
    "finding_lifecycle": "List the six actions used to accept, transfer, investigate, explicitly link, assess and close this exercise finding.",
    "source_silence_closes_finding": "Can later source silence close the point finding automatically? (boolean)",
    "dns_proves_expected_address": "Does a DNS NOERROR response alone prove that the returned address matches an approved expected address? (boolean)",
}


def grade(data, answers):
    key = expected(data); items = []
    for name, value in key.items():
        answer = answers.get(name)
        if name == "join_scope" and isinstance(answer, list) and all(isinstance(item, str) for item in answer):
            correct = len(answer) == len(value) and set(answer) == set(value)
        else:
            correct = type(answer) is type(value) and answer == value
        items.append({"question": name, "correct": correct, "expected": value, "answered": answer})
    return {"score": sum(i["correct"] for i in items), "maximum": len(items), "items": items,
            "scope": "Original offline exercise scoring, not qualification or proof of an operator's independent review.",
            "unknown_answer_keys": sorted(set(answers)-set(key))}


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("duplicate answer key")
        result[key] = value
    return result


def interactive_answers():
    print("Offline training exercise. Answers are not filled automatically; scoring is not human acceptance.")
    while True:
        operator = input("Operator name (self-reported): ").strip()
        if operator and len(operator) <= 256 and "\0" not in operator:
            break
        print("Enter a name of 1–256 characters.")
    answers = {}
    booleans = {"production_visibility_proven", "encrypted_tls_payload_available",
                "source_silence_closes_finding", "dns_proves_expected_address"}
    lists = {"join_scope", "finding_lifecycle"}
    decimals = {"baseline_median_bytes", "baseline_p95_bytes", "signature_id"}
    for number, (name, question) in enumerate(QUESTIONS.items(), 1):
        print(f"\n{number}/{len(QUESTIONS)}. {question}")
        kind = "true/false" if name in booleans else "comma-separated list" if name in lists else "integer count" if name == "baseline_history_records" else "exact decimal digits" if name in decimals else "text"
        while True:
            raw = input(f"Answer ({kind}; Enter = unknown): ").strip()
            if not raw:
                answers[name] = None
                break
            if len(raw) > 256 or "\0" in raw:
                print("Keep the answer within 256 characters.")
                continue
            if name in booleans:
                if raw.lower() not in {"true", "false", "yes", "no"}:
                    print("Use true/false or yes/no, or Enter for unknown.")
                    continue
                value = raw.lower() in {"true", "yes"}
            elif name in lists:
                value = [item.strip() for item in raw.split(",")]
                if any(not item for item in value):
                    print("Separate non-empty items with commas.")
                    continue
            elif name == "baseline_history_records" or name in decimals:
                if not re.fullmatch(r"0|[1-9][0-9]{0,19}", raw):
                    print("Use canonical non-negative decimal digits, at most 20 digits.")
                    continue
                value = int(raw) if name == "baseline_history_records" else raw
            else:
                value = raw
            answers[name] = value
            break
    return operator, answers


def encoded_json(value):
    return (json.dumps(value, indent=2, ensure_ascii=False) + "\n").encode("utf-8")


def write_new(path, raw):
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "wb") as stream:
        stream.write(raw)
        stream.flush()
        os.fsync(stream.fileno())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dataset", type=Path)
    parser.add_argument("--worksheet", type=Path)
    parser.add_argument("--answers", type=Path)
    parser.add_argument("--report", type=Path)
    parser.add_argument("--interactive", action="store_true", help="Prompt for submitted answers; never generate them")
    parser.add_argument("--review-template", type=Path)
    parser.add_argument("--review-draft", type=Path, help="New pending independent-review draft, interactive mode only")
    args = parser.parse_args()
    if args.interactive and not any([args.dataset, args.answers, args.report, args.review_template, args.review_draft]):
        root = Path(__file__).resolve().parents[1]
        packet = root / "artifacts/verification/sec503-real-store-operator"
        args.dataset = root / "artifacts/verification/network-native-pilot-final/native-data.json"
        args.answers, args.report = packet / "answers.json", packet / "operator-score.json"
        args.review_template, args.review_draft = packet / "review-template.json", packet / "review.json"
    if not args.dataset:
        parser.error("--dataset is required unless using the retained localhost --interactive packet")
    if args.interactive and (not args.answers or not args.report or args.worksheet):
        parser.error("--interactive requires new --answers and --report paths and cannot generate a worksheet")
    if (args.review_template or args.review_draft) and (not args.interactive or not args.review_template or not args.review_draft):
        parser.error("--review-template and --review-draft must be supplied together with --interactive")
    if args.interactive:
        outputs = [path for path in [args.answers, args.report, args.review_draft] if path]
        if len({path.resolve() for path in outputs}) != len(outputs):
            parser.error("answers, report and review must use different output paths")
        if any(path.exists() or path.is_symlink() for path in outputs):
            parser.error("an output already exists; choose new paths or score the retained answers without --interactive")
    try:
        raw = args.dataset.read_bytes()
    except OSError:
        parser.error("dataset unavailable; retain the original native pilot packet or supply --dataset")
    if len(raw) > 4 << 20:
        parser.error("dataset exceeds 4 MiB")
    data = json.loads(raw, object_pairs_hook=unique_object)
    review = None
    if args.review_template:
        with args.review_template.open("rb") as stream:
            raw_review = stream.read(8193)
        if len(raw_review) > 8192:
            parser.error("review template exceeds 8 KiB")
        review = json.loads(raw_review, object_pairs_hook=unique_object)
        if (not isinstance(review, dict) or review.get("acceptance") != "PENDING"
                or any(review.get(key) is not None for key in ["reviewer_name", "reviewed_at"])
                or review.get("native_dataset_sha256") != hashlib.sha256(raw).hexdigest()):
            parser.error("review template must be pending, unreviewed and bound to this dataset")
    if args.worksheet:
        args.worksheet.mkdir(parents=True, exist_ok=False)
        text = "# Original offline network investigation exercises\n\nUse the pilot's PCAP, native Zeek/Suricata originals and reviewed metadata.\nThis is generated training data. It does not establish live network health.\n\n"
        text += "\n\n".join(f"{i}. **{key}** — {question}" for i,(key,question) in enumerate(QUESTIONS.items(),1))
        text += "\n\nKeep exact counters, current asset/site authority, uncertainty and original receipts in your review.\n"
        (args.worksheet/"worksheet.md").write_text(text)
        (args.worksheet/"answers-template.json").write_text(json.dumps({k:None for k in QUESTIONS},indent=2)+"\n")
    if args.answers:
        operator = None
        if args.interactive:
            try:
                operator, answers = interactive_answers()
            except (EOFError, KeyboardInterrupt):
                parser.exit(2, "\nInput ended before completion; no answers or report were written.\n")
            raw_answers = encoded_json(answers)
        else:
            raw_answers = args.answers.read_bytes()
        if len(raw_answers) > 8192:
            parser.error("answer budget exceeded")
        answers = json.loads(raw_answers, object_pairs_hook=unique_object)
        if not isinstance(answers, dict):
            parser.error("answers must be an object")
        report = grade(data, answers)
        report["dataset_sha256"] = hashlib.sha256(raw).hexdigest()
        report["answers_sha256"] = hashlib.sha256(raw_answers).hexdigest()
        if args.interactive:
            report.update(operator_name=operator, completed_at=datetime.now(timezone.utc).isoformat(),
                          entry_mode="interactive", operator_identity_verified=False, human_acceptance="PENDING")
        raw_report = encoded_json(report)
        if args.interactive:
            try:
                write_new(args.answers, raw_answers)
                write_new(args.report, raw_report)
                if review is not None:
                    review.update(operator_name=operator, completed_at=report["completed_at"],
                                  answers_sha256=report["answers_sha256"],
                                  score_report_sha256=hashlib.sha256(raw_report).hexdigest())
                    write_new(args.review_draft, encoded_json(review))
            except OSError as error:
                parser.exit(2, f"Output write failed: {error}. Preserve any already-written answers/report; no acceptance was recorded.\n")
        elif args.report:
            with args.report.open("x") as stream:
                json.dump(report,stream,indent=2);stream.write("\n")
        print(json.dumps({"score":report["score"],"maximum":report["maximum"],"qualification":False}))
    if not args.worksheet and not args.answers:
        parser.error("choose --worksheet or --answers")


if __name__ == "__main__":
    main()
