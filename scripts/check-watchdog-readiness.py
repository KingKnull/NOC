#!/usr/bin/env python3
"""Check configured watchdog readiness endpoints without sending pages or changing watchdog state."""
import argparse
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import ssl
import sys
import time

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "watchdog"))
from watchdog import Config, HEALTH_PROTOCOL, HTTPS


def check_readiness(cfg, transport=None):
    transport = transport or HTTPS(cfg)
    checks = []
    for probe in cfg.probes:
        started = time.monotonic()
        healthy, error = transport.probe(probe)
        checks.append({"probe": probe.name, "ready": healthy, "error_class": error,
                       "duration_seconds": round(time.monotonic() - started, 6)})
    return {"status": "passed" if all(item["ready"] for item in checks) else "failed",
            "scope": "Configured TLS endpoint readiness and challenge-v1 only; no delivery, human engagement or service-restoration qualification",
            "recorded_at": datetime.now(timezone.utc).isoformat(),
            "watchdog_id": cfg.watchdog_id, "routing_sha256": cfg.routing_fingerprint(),
            "protocol": HEALTH_PROTOCOL, "python_version": sys.version.split()[0],
            "tls_library": ssl.OPENSSL_VERSION, "checks": checks}


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", required=True)
    parser.add_argument("--output", type=Path, help="New private local JSON evidence file; refuses overwrite")
    args = parser.parse_args(argv)
    try:
        if args.output and args.output.exists():
            raise FileExistsError("Evidence destination exists")
        cfg = Config.load(args.config)
        result = check_readiness(cfg)
        raw = json.dumps(result, indent=2) + "\n"
        if args.output:
            descriptor = os.open(args.output, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
            with os.fdopen(descriptor, "w", encoding="utf8") as output:
                output.write(raw)
                output.flush()
                os.fsync(output.fileno())
        print(raw, end="")
        return 0 if result["status"] == "passed" else 1
    except (OSError, ValueError, TypeError):
        # Configuration/transport exceptions can contain URLs and local paths.
        print("Readiness check could not complete. Check the configuration, local trust and new evidence destination.", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
