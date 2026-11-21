#!/usr/bin/env python3
"""Stage configuration for the existing /opt/splunkforwarder installation.

Reads the commissioned Atlas profile; exports only its client identity and CA.
Never installs packages, changes a source/selection, starts/stops a service,
grants permissions or modifies either forwarder's checkpoints or queues.
"""
import argparse
import configparser
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import ssl
import subprocess


ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location(
    "uf_status", ROOT / "scripts/inspect-local-splunk-forwarder.py")
status = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(status)
uf = status.uf
INSTALLED = Path("/opt/splunkforwarder")
TEMPLATE = ROOT / "deployment/splunk-forwarder/atlas_forwarder/local"


def vendor_disables(home):
    paths = [home / "etc/system/default/inputs.conf",
             *sorted((home / "etc/apps").glob("*/default/inputs.conf"))]
    if not paths[0].is_file():
        raise RuntimeError("Installed forwarder defaults unavailable")
    sections = set()
    for path in paths:
        parser = configparser.RawConfigParser(strict=False)
        with path.open() as source:
            parser.read_file(source)
        sections.update(section for section in parser.sections()
                        if section.startswith(("monitor://", "batch://", "script://", "fschange:")))
    return "".join("\n[" + section + "]\ndisabled = true\n"
                   for section in sorted(sections))


def prepare():
    state = status.selected_profile()  # Includes exact retained listener/client pin.
    if not (INSTALLED / "bin/splunk").is_file():
        raise RuntimeError("Expected an existing /opt/splunkforwarder installation")
    ca = uf.setup.private_read(uf.DIRECTORY / "ca.pem", 65536)
    client = uf.setup.private_read(uf.DIRECTORY / "client.pem", 65536)
    combined = uf.setup.private_read(uf.DIRECTORY / "client-combined.pem", 65536)
    end = combined.find("-----END CERTIFICATE-----")
    if end < 0 or ssl.PEM_cert_to_DER_cert(combined[:end + len("-----END CERTIFICATE-----")]) != ssl.PEM_cert_to_DER_cert(client):
        raise RuntimeError("Export client identity differs from the pinned certificate")
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    context.load_cert_chain(uf.DIRECTORY / "client-combined.pem")
    # Validate existing trust/lifetime without generating or rotating any key.
    for name, purpose in (("client", "sslclient"), ("server", "sslserver")):
        result = subprocess.run(
            ["openssl", "verify", "-CAfile", str(uf.DIRECTORY / "ca.pem"),
             "-purpose", purpose, str(uf.DIRECTORY / (name + ".pem"))],
            stdin=subprocess.DEVNULL, capture_output=True, timeout=5)
        if result.returncode:
            raise RuntimeError("Retained " + name + " certificate is invalid or expired; renew through reviewed TLS operation")
    # Construct everything before publishing. Existing differing exports fail
    # closed, preserving the earlier reviewable configuration and client key.
    files = {"local/outputs.conf": (TEMPLATE / "outputs.conf").read_text(),
             "local/server.conf": (TEMPLATE / "server.conf").read_text(),
             "local/inputs.conf": (TEMPLATE / "inputs.conf").read_text() + vendor_disables(INSTALLED),
             "auth/ca.pem": ca, "auth/client-combined.pem": combined}
    directory = uf.DIRECTORY / "installed-app"
    app = directory / "atlas_forwarder"
    for path in (directory, app, app / "local", app / "auth"):
        uf.private(path)
    for name, value in files.items():
        path = app / name
        if path.exists() or path.is_symlink():
            if uf.setup.private_read(path, 65536) != value:
                raise RuntimeError("Retained installed-app export differs; preserve and review it before preparing again")
    for name, value in files.items():
        uf.publish(app / name, value)
    report = {"state": "prepared_only", "installed_home": str(INSTALLED),
              "bundle": str(app), "source_id": state["source_id"],
              "destination": "127.0.0.1:17414 raw mutual TLS",
              "files_sha256": {name: hashlib.sha256(value.encode()).hexdigest()
                               for name, value in files.items()},
              "private_material": "Only CA certificate and pinned client certificate/key; no server key or CA key exported",
              "collection": "labelled probe only; journal disabled pending permission review and commissioning",
              "legacy_service": "not changed; stop before starting this output to avoid duplicate host capture",
              "delivery": "not tested; no per-event application/indexer ACK"}
    uf.publish(directory / "prepared.json", json.dumps(report, indent=2) + "\n")
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    argparse.ArgumentParser(description=__doc__).parse_args()
    os.umask(0o077)
    prepare()
