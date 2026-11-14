#!/usr/bin/env python3
"""Generate and score original operator exercises from the offline native pilot."""
import argparse
import hashlib
import json
from pathlib import Path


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
        if name == "join_scope" and isinstance(answer, list):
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


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dataset", type=Path, required=True)
    parser.add_argument("--worksheet", type=Path)
    parser.add_argument("--answers", type=Path)
    parser.add_argument("--report", type=Path)
    args = parser.parse_args()
    raw = args.dataset.read_bytes()
    if len(raw) > 4 << 20:
        parser.error("dataset exceeds 4 MiB")
    data = json.loads(raw, object_pairs_hook=unique_object)
    if args.worksheet:
        args.worksheet.mkdir(parents=True, exist_ok=False)
        text = "# Original offline network investigation exercises\n\nUse the pilot's PCAP, native Zeek/Suricata originals and reviewed metadata.\nThis is generated training data. It does not establish live network health.\n\n"
        text += "\n\n".join(f"{i}. **{key}** — {question}" for i,(key,question) in enumerate(QUESTIONS.items(),1))
        text += "\n\nKeep exact counters, current asset/site authority, uncertainty and original receipts in your review.\n"
        (args.worksheet/"worksheet.md").write_text(text)
        (args.worksheet/"answers-template.json").write_text(json.dumps({k:None for k in QUESTIONS},indent=2)+"\n")
    if args.answers:
        raw_answers = args.answers.read_bytes()
        if len(raw_answers) > 8192:
            parser.error("answer budget exceeded")
        answers = json.loads(raw_answers, object_pairs_hook=unique_object)
        if not isinstance(answers, dict):
            parser.error("answers must be an object")
        report = grade(data, answers)
        report["dataset_sha256"] = hashlib.sha256(raw).hexdigest()
        if args.report:
            with args.report.open("x") as stream:
                json.dump(report,stream,indent=2);stream.write("\n")
        print(json.dumps({"score":report["score"],"maximum":report["maximum"],"qualification":False}))
    if not args.worksheet and not args.answers:
        parser.error("choose --worksheet or --answers")


if __name__ == "__main__":
    main()
