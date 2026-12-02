#!/usr/bin/env python3
"""Check immutable source images and optional deployment image overrides; never deploy."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import sys

ROOT = Path(__file__).resolve().parents[1]
IMAGE = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:/-]*@sha256:[0-9a-f]{64}\Z")


def check(env_file=None):
    lock = json.loads((ROOT / "deployment/release-images.lock.json").read_text())
    images = lock.get("images", {})
    if lock.get("schema_version") != 1 or len(images) != 6 or any(not IMAGE.fullmatch(value) or not value.startswith(name + "@") for name, value in images.items()):
        raise ValueError("invalid reviewed image lock")
    expected = set(images.values())
    dockerfile = (ROOT / "Dockerfile").read_text()
    bases = re.findall(r"^FROM\s+(\S+)", dockerfile, re.M)
    if len(bases) != 3 or any(value not in expected for value in bases):
        raise ValueError("Docker base images differ from the reviewed immutable lock")
    if "RUN npm ci --no-audit --no-fund" not in dockerfile or re.search(r"\bnpm\s+install\b", dockerfile):
        raise ValueError("container dependency installation must reject manifest/lockfile drift")
    runtime = lock.get("runtime", {})
    required = {"deployment/runtime-snapshot.list", "deployment/runtime-packages.amd64.lock",
                "deployment/runtime-debs.amd64.sha256", "scripts/install-runtime-packages.sh"}
    inputs = runtime.get("input_sha256", {})
    if runtime.get("architecture") != "amd64" or set(inputs) != required:
        raise ValueError("missing reviewed runtime package inputs")
    for name, digest in inputs.items():
        if hashlib.sha256((ROOT / name).read_bytes()).hexdigest() != digest:
            raise ValueError("runtime package inputs differ from the reviewed lock")
    if "RUN sh /tmp/install-runtime-packages.sh /tmp/atlas-runtime-inputs" not in dockerfile or re.search(r"^RUN.*apt-get", dockerfile, re.M):
        raise ValueError("runtime must use the verified snapshot/package installer")
    packages = (ROOT / "deployment/runtime-packages.amd64.lock").read_text().splitlines()
    if len(packages) != len(set(packages)) or not packages or any(not re.fullmatch(r"[a-z0-9][a-z0-9+.:\-]*=[A-Za-z0-9.+:~\-]+", value) for value in packages):
        raise ValueError("invalid exact runtime package closure")
    compose = (ROOT / "deployment/compose.yaml").read_text()
    variables = ("NOC_POSTGRES_IMAGE", "NOC_KEYCLOAK_IMAGE", "NOC_CADDY_IMAGE")
    for variable in variables:
        match = re.search(r"\$\{" + variable + r":-([^}]+)\}", compose)
        if not match or match.group(1) not in expected:
            raise ValueError("default service image differs from the reviewed immutable lock")
    if env_file is not None:
        fd = os.open(env_file, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
        with os.fdopen(fd, "rb") as handle:
            metadata = os.fstat(handle.fileno())
            if not stat.S_ISREG(metadata.st_mode) or metadata.st_size > 65536:
                raise ValueError("deployment image input must be a bounded regular file")
            raw = handle.read(65537)
        if len(raw) > 65536:
            raise ValueError("deployment image input exceeds its bound")
        values = {}
        for line in raw.decode("utf-8").splitlines():
            if not line.strip() or line.lstrip().startswith("#"):
                continue
            key, sep, value = line.partition("=")
            if not sep or not re.fullmatch(r"[A-Z][A-Z0-9_]*", key) or key in values:
                raise ValueError("deployment image input has invalid or duplicate assignments")
            values[key] = value.strip().strip('"\'')
        for variable in ("NOC_APP_IMAGE",) + variables:
            value = values.get(variable)
            if value is None and variable != "NOC_APP_IMAGE":
                continue
            if not isinstance(value, str) or not IMAGE.fullmatch(value):
                raise ValueError("release application image and supplied service overrides require immutable digests")
    return len(bases) + len(variables)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--env", type=Path, help="explicit resolved deployment env; image values are never printed")
    args = parser.parse_args()
    try:
        count = check(args.env)
    except (OSError, ValueError, TypeError, AttributeError):
        print("Release input check failed: invalid/mutable source or deployment image inputs.", file=sys.stderr)
        return 1
    print(f"Checked {count} immutable base/default-service images, strict npm and reviewed runtime snapshot/package/hash inputs.")
    print("Built application artifacts, security scans, SBOM and rollback remain separate release gates.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
