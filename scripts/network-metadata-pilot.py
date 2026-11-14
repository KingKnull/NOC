#!/usr/bin/env python3
"""Original offline PCAP -> pinned Zeek/Suricata -> allowlisted metadata.

No live capture, network scanning, system installation or service changes.
Native originals and their SHA-256 fingerprints remain in the output directory;
the API journal receives exact canonical metadata envelopes, not packet bodies.
"""
import argparse
from datetime import datetime, timezone
from decimal import Decimal
import hashlib
import json
import os
from pathlib import Path
import socket
import ssl
import struct
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]
ZEEK = "zeek/zeek@sha256:524cb0ce29f26a6a954fb9c357a8f92b95812476d8240f0ece26617ace249dd0"


def run(command, cwd=None, env=None):
    result = subprocess.run(command, cwd=cwd, env=env, stdout=subprocess.PIPE,
                            stderr=subprocess.PIPE, timeout=120, check=False)
    if result.returncode:
        raise RuntimeError(f"{Path(command[0]).name} failed: " + result.stderr.decode(errors="replace")[-3000:])
    return result.stdout.decode(errors="replace")


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def stamp(seconds):
    return datetime.fromtimestamp(float(seconds), timezone.utc).isoformat().replace("+00:00", "Z")


def checksum(raw):
    if len(raw) % 2:
        raw += b"\0"
    n = sum(struct.unpack("!" + "H" * (len(raw) // 2), raw))
    while n >> 16:
        n = (n & 65535) + (n >> 16)
    return (~n) & 65535


class Capture:
    def __init__(self, path):
        self.stream = path.open("xb")
        self.stream.write(struct.pack("<IHHIIII", 0xa1b2c3d4, 2, 4, 0, 0, 65535, 1))
        self.start = time.time() - 120
        self.clock = self.start
        self.packets = 0

    def packet(self, src, dst, protocol, transport):
        a, b = socket.inet_aton(src), socket.inet_aton(dst)
        header = struct.pack("!BBHHHBBH4s4s", 0x45, 0, len(transport) + 20, self.packets % 65536, 0, 64, protocol, 0, a, b)
        header = header[:10] + struct.pack("!H", checksum(header)) + header[12:]
        frame = bytes.fromhex("0200000000020200000000010800") + header + transport
        sec = int(self.clock)
        self.stream.write(struct.pack("<IIII", sec, int((self.clock-sec)*1000000), len(frame), len(frame)) + frame)
        self.clock += .01
        self.packets += 1

    def tcp(self, src, dst, sport, dport, seq, ack, flags, body=b""):
        pseudo = socket.inet_aton(src) + socket.inet_aton(dst) + struct.pack("!BBH", 0, 6, 20 + len(body))
        tcp = struct.pack("!HHIIBBHHH", sport, dport, seq, ack, 0x50, flags, 65535, 0, 0) + body
        tcp = tcp[:16] + struct.pack("!H", checksum(pseudo + tcp)) + tcp[18:]
        self.packet(src, dst, 6, tcp)

    def conversation(self, sport, dport, messages):
        src, dst = "192.0.2.5", "192.0.2.10"
        a, b = 1000, 5000
        self.tcp(src, dst, sport, dport, a, 0, 2); a += 1
        self.tcp(dst, src, dport, sport, b, a, 18); b += 1
        self.tcp(src, dst, sport, dport, a, b, 16)
        for direction, body in messages:
            if direction == "client":
                self.tcp(src, dst, sport, dport, a, b, 24, body); a += len(body)
                self.tcp(dst, src, dport, sport, b, a, 16)
            else:
                self.tcp(dst, src, dport, sport, b, a, 24, body); b += len(body)
                self.tcp(src, dst, sport, dport, a, b, 16)
        self.tcp(src, dst, sport, dport, a, b, 17); a += 1
        self.tcp(dst, src, dport, sport, b, a, 17); b += 1
        self.tcp(src, dst, sport, dport, a, b, 16)

    def dns(self, query, rcode, index):
        encoded = b"".join(bytes([len(label)]) + label.encode() for label in query.split(".")) + b"\0"
        question = encoded + struct.pack("!HH", 1, 1)
        req = struct.pack("!HHHHHH", index, 0x100, 1, 0, 0, 0) + question
        answer = b"\xc0\x0c" + struct.pack("!HHIH", 1, 1, 60, 4) + socket.inet_aton("192.0.2.10") if rcode == 0 else b""
        res = struct.pack("!HHHHHH", index, 0x8180 | rcode, 1, int(rcode == 0), 0, 0) + question + answer
        for src, dst, sport, dport, body in [("192.0.2.5", "192.0.2.53", 53000+index, 53, req), ("192.0.2.53", "192.0.2.5", 53, 53000+index, res)]:
            udp = struct.pack("!HHHH", sport, dport, len(body)+8, 0) + body
            self.packet(src, dst, 17, udp)


def tls_messages(output):
    cert, key = output / "exercise-cert.pem", output / "exercise-key.pem"
    run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-keyout", str(key), "-out", str(cert), "-days", "1", "-subj", "/CN=pilot.atlas.test", "-addext", "subjectAltName=DNS:pilot.atlas.test"])
    os.chmod(key, 0o600)
    client_context = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    client_context.check_hostname = False  # Offline transcript uses an original self-signed test certificate.
    client_context.verify_mode = ssl.CERT_NONE
    client_context.maximum_version = ssl.TLSVersion.TLSv1_2
    server_context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    server_context.maximum_version = ssl.TLSVersion.TLSv1_2
    server_context.load_cert_chain(cert, key)
    ci, co, si, so = [ssl.MemoryBIO() for _ in range(4)]
    client = client_context.wrap_bio(ci, co, server_hostname="pilot.atlas.test")
    server = server_context.wrap_bio(si, so, server_side=True)
    messages = []
    complete = set()
    for _ in range(20):
        for name, engine, outgoing, incoming in [("client", client, co, si), ("server", server, so, ci)]:
            try:
                engine.do_handshake(); complete.add(name)
            except ssl.SSLWantReadError:
                pass
            body = outgoing.read()
            if body:
                messages.append((name, body)); incoming.write(body)
        if len(complete) == 2:
            return messages
    raise RuntimeError("original offline TLS handshake failed")


def prepare(output):
    capture = Capture(output / "exercise.pcap")
    capture.dns("pilot.atlas.test", 0, 1)
    capture.dns("missing.atlas.test", 3, 2)
    for i in range(25):
        path = "/atlas-offline-exercise" if i == 24 else "/health/" + "x"*(i+1)
        req = f"GET {path} HTTP/1.1\r\nHost: pilot.atlas.test\r\nConnection: close\r\n\r\n".encode()
        body = b"original benign localhost exercise"
        res = f"HTTP/1.1 200 OK\r\nContent-Length: {len(body)}\r\nConnection: close\r\n\r\n".encode()+body
        capture.conversation(50100+i, 80, [("client", req), ("server", res)])
    capture.conversation(50443, 443, tls_messages(output))
    capture.stream.close()
    rule = 'alert http any any -> any any (msg:"ATLAS original benign offline exercise"; flow:established,to_server; http.uri; content:"/atlas-offline-exercise"; sid:9900001; rev:1;)\n'
    (output / "exercise.rules").write_text(rule)
    return {"capture_from": stamp(capture.start-1), "capture_to": stamp(time.time()+1), "pcap_sha256": sha((output/"exercise.pcap").read_bytes()), "packets": capture.packets}


def exact(v):
    n = Decimal(str(v))
    if n != n.to_integral_value() or n < 0 or n > 18446744073709551615:
        raise ValueError("native counter is not a uint64")
    return str(int(n))


def normalize(output, capture):
    records = {"zeek": [], "suricata": []}
    for filename, kind in [("conn.log", "conn"), ("dns.log", "dns"), ("ssl.log", "tls")]:
        for line in (output/"zeek"/filename).read_bytes().splitlines():
            row = json.loads(line, parse_float=Decimal)
            record = {"schema_version": 1, "profile_hash": "", "kind": kind, "observed_at": stamp(row["ts"]), "uid": row["uid"], "src": row["id.orig_h"], "dst": row["id.resp_h"], "src_port": exact(row["id.orig_p"]), "dst_port": exact(row["id.resp_p"]), "protocol": row.get("proto", "tcp"), "fields": {}}
            if kind == "conn":
                record["fields"] = {key: exact(row[native]) for key, native in [("orig_bytes", "orig_bytes"), ("resp_bytes", "resp_bytes"), ("orig_packets", "orig_pkts"), ("resp_packets", "resp_pkts")]}
                record["fields"].update(duration_ms=exact((row.get("duration", Decimal(0))*1000).to_integral_value()), conn_state=row["conn_state"])
            elif kind == "dns":
                record["protocol"] = row.get("proto", "udp")
                record["fields"] = {"query": row.get("query", ""), "qtype": row.get("qtype_name", "unknown"), "rcode": row.get("rcode_name", "unknown"), "answers": ",".join(row.get("answers", [])[:16])}
            else:
                record["fields"] = {"version": row.get("version", "unknown"), "cipher": row.get("cipher", ""), "server_name": row.get("server_name", ""), "established": str(row.get("established", False)).lower()}
            record["native_sha256"] = sha(line)
            records["zeek"].append({"native_sha256": sha(line), "record": record})
    for line in (output/"suricata"/"eve.json").read_bytes().splitlines():
        row = json.loads(line)
        if row["event_type"] == "alert":
            alert = row["alert"]
            r = {"schema_version": 1, "profile_hash": "", "kind": "alert", "observed_at": stamp(datetime.fromisoformat(row["timestamp"]).timestamp()), "uid": exact(row["flow_id"]), "src": row["src_ip"], "dst": row["dest_ip"], "src_port": exact(row["src_port"]), "dst_port": exact(row["dest_port"]), "protocol": row["proto"].lower(), "fields": {key: str(alert.get(key, "")) for key in ["signature", "signature_id", "rev", "severity", "category", "action"]}}
        elif row["event_type"] == "stats":
            stats = row["stats"]; fields = {}
            for section, native_key, key in [("capture", "kernel_packets", "capture_packets"), ("capture", "kernel_drops", "capture_drops"), ("decoder", "pkts", "decoder_packets")]:
                if native_key in stats.get(section, {}):
                    fields[key] = exact(stats[section][native_key])
            r = {"schema_version": 1, "profile_hash": "", "kind": "stats", "observed_at": stamp(datetime.fromisoformat(row["timestamp"]).timestamp()), "fields": fields}
        else:
            continue
        r["native_sha256"] = sha(line)
        records["suricata"].append({"native_sha256": sha(line), "record": r})
    kinds = [r["record"]["kind"] for r in records["zeek"]]
    if not all(k in kinds for k in ["conn", "dns", "tls"]) or not any(r["record"]["kind"] == "alert" for r in records["suricata"]):
        raise RuntimeError("native protocol/finding acceptance criteria missing")
    capture["capture_to"] = stamp(time.time()+2)
    data = {**capture, "records": records, "zeek_version": "9.0.1", "suricata_version": "7.0.10", "zeek_policy_sha256": sha(b"Zeek 9.0.1 default base scripts; LogAscii::use_json=T"), "suricata_policy_sha256": sha((output/"exercise.rules").read_bytes())}
    (output/"native-data.json").write_text(json.dumps(data, indent=2)+"\n")
    return data


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", action="store_true")
    parser.add_argument("--prepare-only", action="store_true")
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    if not args.run or os.geteuid() == 0 or args.output.exists():
        parser.error("use --run, an ordinary user and a new output directory")
    output = args.output.resolve(); output.mkdir(mode=0o700, parents=True)
    capture = prepare(output)
    if args.prepare_only:
        print(json.dumps(capture)); return
    zeek, suricata = output/"zeek", output/"suricata"; zeek.mkdir(); suricata.mkdir()
    docker = ["docker", "run", "--rm", "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--memory", "256m", "--cpus", "1", "--pids-limit", "64", "--user", f"{os.getuid()}:{os.getgid()}", "--tmpfs", "/tmp:rw,noexec,nosuid,size=32m", "-v", f"{output}/exercise.pcap:/captures/exercise.pcap:ro", "-v", f"{zeek}:/output:rw", "-w", "/output", "--entrypoint", "zeek", ZEEK]
    version = run(docker+["--version"])
    if "9.0.1" not in version:
        raise RuntimeError("unexpected Zeek engine version")
    run(docker+["-Cr", "/captures/exercise.pcap", "LogAscii::use_json=T"])
    private = ROOT/".local/network-pilot-tools/suricata-root"
    env = dict(os.environ, LD_LIBRARY_PATH=str(private/"usr/lib/x86_64-linux-gnu"))
    binary = private/"usr/bin/suricata"
    if "7.0.10" not in run([str(binary), "-V"], env=env):
        raise RuntimeError("unexpected Suricata engine version")
    run([str(binary), "-r", str(output/"exercise.pcap"), "-c", str(private/"etc/suricata/suricata.yaml"), "-S", str(output/"exercise.rules"), "-l", str(suricata), "--runmode", "single", "--set", "unix-command.enabled=no"], env=env)
    data = normalize(output, capture)
    manifest = {str(p.relative_to(output)): sha(p.read_bytes()) for p in output.rglob("*") if p.is_file() and p.name != "exercise-key.pem"}
    (output/"manifest.json").write_text(json.dumps({"sha256": manifest, "zeek_image": ZEEK, "suricata_binary_sha256": sha(binary.read_bytes()), "adapter_sha256": sha(Path(__file__).read_bytes()), "offline_only": True, "production_ready": False}, indent=2)+"\n")
    print(json.dumps({"records": {k:len(v) for k,v in data["records"].items()}, "native_data": str(output/"native-data.json"), "offline_only": True}))


if __name__ == "__main__":
    main()
