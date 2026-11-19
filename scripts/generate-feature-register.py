#!/usr/bin/env python3
"""Render the source-reviewed feature catalogue as complete JSON, CSV and Markdown."""
import argparse
import csv
import io
import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "docs/feature-register/catalogue.json"
OUTPUT = ROOT / "docs/feature-register"


def assemble(source, absent=None):
    absent = {} if absent is None else absent
    features, seen = [], set()
    for field in ("audit_report", "decision_audit_report"):
        if source.get(field):
            assert (ROOT / source[field]).is_file(), f"Missing {field}"
    columns = source["columns"]
    required = {"id", "feature", "implementation", "priority", "milestone", "complexity", "missing_functionality", "acceptance_criteria", "data_requirement"}
    assert len(columns) == len(required) and set(columns) == required, "Catalogue columns changed without updating the register contract"
    for domain in source["domains"]:
        for reference in domain["references"]:
            # Verification artifacts are written under the gitignored artifacts/
            # tree, so a fresh checkout legitimately lacks them. Never fabricate
            # them: source references must exist, absent artifact references are
            # reported in a warning instead of failing the render.
            if reference.startswith("artifacts/"):
                if not (ROOT / reference).is_file():
                    absent.setdefault(domain["id"], []).append(reference)
                continue
            assert (ROOT / reference).is_file(), f"Missing evidence reference: {reference}"
        for row in domain["features"]:
            assert len(row) == len(columns), f"Incomplete feature: {row[:2]}"
            feature = dict(zip(columns, row))
            identifier = feature["id"]
            assert re.fullmatch(domain["id"] + r"-\d{3}", identifier) and identifier not in seen, identifier
            assert all(isinstance(value, str) and value.strip() for value in feature.values()), identifier
            assert feature["implementation"] in {"missing", "partial", "implemented"}, identifier
            assert feature["priority"] in {"P0", "P1", "P2", "P3"}, identifier
            assert feature["milestone"] in {"Pilot", "Production", "v1", "v2", "Optional"}, identifier
            assert feature["complexity"] in {"S", "M", "L", "XL"}, identifier
            seen.add(identifier)
            architectural_gap = identifier in source["architectural_gaps"]
            gap_kinds = [{"missing": "missing_feature", "partial": "partial_implementation",
                          "implemented": "unqualified_feature"}[feature["implementation"]]]
            if feature["implementation"] == "partial":
                gap_kinds.append("unqualified_feature")
            if architectural_gap:
                gap_kinds.append("architectural_gap")
            features.append({
                **feature, "functional_domain": domain["name"], "engine": domain["engine"],
                "qualification": "unqualified", "architectural_gap": identifier in source["architectural_gaps"],
                "gap_kind": "architectural_gap" if identifier in source["architectural_gaps"] else
                    {"missing": "missing_feature", "partial": "partial_implementation", "implemented": "unqualified_feature"}[feature["implementation"]],
                "gap_kinds": gap_kinds,
                "technical_dependencies": domain["dependencies"],
                "depends_on_feature_ids": source.get("feature_prerequisites", {}).get(identifier, []),
                "security_implications": domain["security"],
                "api_database_requirements": {"current_foundation": domain["api_database"], "required_for_this_feature": feature["data_requirement"]},
                "related_requirement_ids": domain["requirements"], "related_acceptance_ids": domain["acceptance"],
                "competitive_reference": domain["competitors"], "source_references": domain["references"],
                "implementation_evidence_note": "Source and test references establish the named foundation only; installed acceptance is unproven." if feature["implementation"] != "missing" else
                    "No implementation is claimed for this feature; references describe requirements and related foundations.",
                "evidence_required_to_complete": [
                    "Exact supported installation/device/protocol versions, configuration and named executor/reviewer.",
                    "A reproducible trace proving this feature's acceptance criterion: " + feature["acceptance_criteria"],
                    "Current-authority/workspace/site negative tests and relevant failure/recovery tests on the installed path.",
                    "Applicable release-gate evidence, measured limits, residual-risk decisions and operational sign-off.",
                ],
                "accountable_owner": "Unassigned", "production_ready": False,
            })
    assert set(source["architectural_gaps"]) <= seen, "Unknown architectural-gap feature ID"
    prerequisites = source.get("feature_prerequisites", {})
    assert set(prerequisites) <= seen, "Unknown prerequisite owner"
    for identifier, dependencies in prerequisites.items():
        assert set(dependencies) <= seen and identifier not in dependencies, identifier
        assert len(dependencies) == len(set(dependencies)), identifier
    visiting, visited = set(), set()
    def visit(identifier):
        assert identifier not in visiting, f"Cyclic feature prerequisites at {identifier}"
        if identifier in visited:
            return
        visiting.add(identifier)
        for dependency in prerequisites.get(identifier, []):
            visit(dependency)
        visiting.remove(identifier)
        visited.add(identifier)
    for identifier in seen:
        visit(identifier)
    for field, document, pattern in [
        ("related_requirement_ids", "docs/PRODUCT_REQUIREMENTS.md", r"\| (F-\d{3}) \|"),
        ("related_acceptance_ids", "docs/TESTING_AND_ACCEPTANCE.md", r"\| (AC-\d{2}) \|"),
    ]:
        authoritative = set(re.findall(pattern, (ROOT / document).read_text()))
        referenced = {identifier for feature in features for identifier in feature[field]}
        assert referenced == authoritative, (field, "missing", authoritative - referenced, "unknown", referenced - authoritative)
    return {"version": "1.0", "review_date": source["review_date"], "scope": source["scope"],
            "last_updated": source.get("last_updated", source["review_date"]),
            "validation_record": source.get("validation_record", "artifacts/verification/enterprise-feature-register-020.json"),
            "audit_report": source.get("audit_report"),
            "decision_audit_report": source.get("decision_audit_report"),
            "decision_audit_date": source.get("decision_audit_date"),
            "evidence_policy": source["evidence_policy"], "classification": source["classification"],
            "complexity_scale": source["complexity_scale"], "audit_corrections": source["audit_corrections"],
            "lab_candidate": source["lab_candidate"], "features": features}


def markdown(register):
    features = register["features"]
    counts = {state: sum(feature["implementation"] == state for feature in features) for state in ["implemented", "partial", "missing"]}
    text = ["# AETHER ATLAS — Enterprise Feature Gap Register v1.0", "", f"Initial catalogue source review: {register['review_date']}; latest catalogue update: {register['last_updated']}. Production readiness is not established.", "", register["scope"], "",
        f"This register contains **{len(features)} features**: {counts['implemented']} implemented foundations, {counts['partial']} partial implementations and {counts['missing']} missing features. All remain unqualified for their full declared release scope. Architectural gaps are an additional classification, not a fourth mutually exclusive implementation state.", "",
        "The [complete JSON](feature-register/enterprise-feature-gap-register.v1.json) and [CSV](feature-register/enterprise-feature-gap-register.v1.csv) contain every requested field for every row: dependencies, security, API/database work, acceptance, milestone, complexity, competitive reference and completion evidence. The [catalogue](feature-register/catalogue.json) is the editable source; regenerate with `python3 scripts/generate-feature-register.py` and verify with `python3 scripts/generate-feature-register.py --check`. The [current validation record](../" + register["validation_record"] + ") records artifact identities and the limits of these checks. The [initial 5 November validation](../artifacts/verification/enterprise-feature-register-020.json) remains historical evidence for that catalogue snapshot.", "",
        "## Evidence and scope rules", "", *["- " + rule for rule in register["evidence_policy"]], "",
        "Complexity is a preliminary relative estimate: S = bounded single-component work; M = several coordinated components; L = a substantial integration/workflow; XL = a new engine or distributed assurance programme. These are not calendar estimates. Re-estimate after pilot scope and engineering capacity are known.", "",
        "The JSON/CSV include explicit feature-ID prerequisites alongside domain dependencies. A prerequisite describes a capability needed for full acceptance, not a requirement to postpone all design or implementation. Empty prerequisite lists do not waive the domain's security, operating or evidence requirements. Related F/AC references are domain-level context and must be refined against each row's exact acceptance scope during implementation.", "",
        "Original [F-001–F-045 requirements](PRODUCT_REQUIREMENTS.md), [AC-01–AC-44 acceptance](TESTING_AND_ACCEPTANCE.md) and [execution gates](EXECUTION_ROADMAP.md) remain authoritative. References provide requirement context; they do not establish that a broad acceptance scenario is covered or passed by a feature row.", "",
        "The JSON/CSV `gap_kinds` array preserves overlapping classifications: a partial implementation can also be unqualified and an architectural gap. The existing `gap_kind` field remains a single primary label for compatibility; use `implementation`, `qualification`, `architectural_gap` and `gap_kinds` together for audit decisions. A missing feature has no operational implementation to qualify yet.", "",
        "## Corrections to the supplied audit", "", *["- " + correction for correction in register["audit_corrections"]], "",
        "## Engine boundaries", "", "| Engine | Owns |", "| --- | --- |",
        "| Discovery | Assets, resource discovery, source reconciliation, topology and relationships |",
        "| Monitoring | Collectors, telemetry, device/protocol packs, deterministic detection and coverage |",
        "| Intelligence | Correlation, probable cause, service impact, availability/SLOs and operational measurements |",
        "| Operations | Incident/problem/change workflows, paging, controlled execution and operator presentation |",
        "| Trust | Identity, isolation, evidence, retention, security, installation and recovery |", "",
        "These are ownership boundaries within the existing modular architecture, not a mandate to create five services or five new navigation modules.", "",
        "## Inventory summary", "",
        "Counts include the operating-assurance and qualification activities retained in the catalogue. They measure backlog scope, not readiness or engineering completion percentages.", "",
        "| Engine | Implemented foundations | Partial | Missing | Total | Architectural gaps |", "| --- | --- | --- | --- | --- | --- |"]
    for engine in ["Discovery", "Monitoring", "Intelligence", "Operations", "Trust"]:
        rows = [feature for feature in features if feature["engine"] == engine]
        text.append("| " + " | ".join(map(str, [engine, *[sum(feature["implementation"] == state for feature in rows) for state in ["implemented", "partial", "missing"]], len(rows), sum(feature["architectural_gap"] for feature in rows)])) + " |")
    text += ["", "Priorities: " + "; ".join(f"{priority}: {sum(feature['priority'] == priority for feature in features)}" for priority in ["P0", "P1", "P2", "P3"]) + ". All full-scope qualification remains open.", ""]
    if register["audit_report"]:
        text += ["The [source audit](../" + register["audit_report"] + ") explains the five critical gap families, corrections to the supplied assessment and concrete qualification exits.", ""]
    if register["decision_audit_report"]:
        text += ["The [current project gap audit](../" + register["decision_audit_report"] + ") is the decision view checked on " + register["decision_audit_date"] + ". It verifies catalogue counts and selected source claims, records historical source findings and subsequent corrections and fixes documentation drift. It does not rerun the test suite or qualify any release gate.", ""]
    text += ["## Feature inventory", ""]
    domains = list(dict.fromkeys(feature["functional_domain"] for feature in features))
    def cell(value): return str(value).replace("|", "\\|").replace("\n", " ")
    for domain in domains:
        text += ["### " + domain, "", "| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |", "| --- | --- | --- | --- | --- | --- |"]
        for feature in features:
            if feature["functional_domain"] == domain:
                text.append("| " + " | ".join(cell(value) for value in [feature["id"], feature["feature"], feature["implementation"], feature["missing_functionality"], feature["priority"] + " / " + feature["milestone"], feature["complexity"]]) + " |")
        text.append("")
    text += ["## Build order and release control", "",
        "P0 closes the supported installation's detection-to-response-to-verified-recovery loop, isolation/identity, actual paging, collector budgets, browser operation and applicable offline/HA/restore/security/capacity gates. A lab check is not an installed pilot acceptance.", "",
        "P1 adds the required discovery/topology, selected vendor packs, configuration history, explainable correlation, service intelligence and justified local integrations. Bring a P1 capability into the pilot when its declared failure contract needs it. P2/P3 expansion remains demand-driven and retains privileged-execution prerequisites.", "",
        "The local qualification candidate is Debian 13.7, PostgreSQL 17.11 and Telegraf 1.40.3 in the authoring environment. It does not establish Ubuntu 24.04 support, real network-device/gateway/identity acceptance or a commissioned production topology. Device, gateway, IdP and operational owners are still unassigned.", "",
        "Mark a row complete only after its exact acceptance criterion and applicable original requirements pass with reproducible installed evidence, current source/build/configuration identities, measured workload/failure limits and an accountable review. A test count, checked task, architecture diagram or generic vendor response is insufficient.", ""]
    return "\n".join(text)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="Validate catalogue and reject stale generated artifacts without writing files")
    args = parser.parse_args()
    source = json.loads(SOURCE.read_text())
    absent = {}
    register = assemble(source, absent)
    if absent:
        total = sum(len(items) for items in absent.values())
        detail = "; ".join(key + ": " + ", ".join(items) for key, items in sorted(absent.items()))
        print("Warning: " + str(total) + " referenced verification artifact(s) absent from this checkout (gitignored artifacts/ tree): " + detail)
    stream = io.StringIO(newline="")
    writer = csv.DictWriter(stream, fieldnames=list(register["features"][0]))
    writer.writeheader()
    for feature in register["features"]:
        writer.writerow({key: json.dumps(value, ensure_ascii=False) if isinstance(value, (dict, list)) else value for key, value in feature.items()})
    artifacts = {
        OUTPUT / "enterprise-feature-gap-register.v1.json": json.dumps(register, indent=2) + "\n",
        OUTPUT / "enterprise-feature-gap-register.v1.csv": stream.getvalue(),
        ROOT / "docs/ENTERPRISE_FEATURE_GAP_REGISTER.md": markdown(register),
    }
    if args.check:
        for path, content in artifacts.items():
            label = path.relative_to(ROOT) if path.is_relative_to(ROOT) else path
            assert path.is_file() and path.read_bytes() == content.encode("utf-8"), f"Stale artifact: {label}"
    else:
        OUTPUT.mkdir(parents=True, exist_ok=True)
        for path, content in artifacts.items():
            path.write_text(content, encoding="utf-8", newline="")
    action = "Checked" if args.check else "Generated"
    print(f"{action} {len(register['features'])} complete feature rows; all 45 requirement and 44 acceptance references are preserved.")


if __name__ == "__main__":
    main()
