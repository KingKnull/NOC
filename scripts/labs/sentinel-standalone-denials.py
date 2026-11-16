#!/usr/bin/env python3
"""Read-only authority denials against an explicitly owned running API lab.
Never contacts an operating endpoint; verifies the process executable and pins
the private runtime, executable, identity fingerprint and actual responses.
"""
import argparse
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import ssl
import tempfile

ROOT = Path(__file__).resolve().parents[2]

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--name', required=True)
    args = parser.parse_args()
    if os.geteuid() == 0 or not re.fullmatch(r'sentinel-standalone-ingest-[0-9]{3}', args.name):
        parser.error('non-root explicitly named standalone disposable lab required')
    lab = ROOT/'.local/atlas-build'/args.name
    runtime = lab/'runtime'
    output = ROOT/'artifacts/verification'/(args.name+'-direct-denials.json')
    if output.exists():
        parser.error('existing evidence preserved')
    snapshots = json.loads((runtime/'standalone-profile.json').read_text())
    pid = snapshots[-1]['api_pid']
    binary = lab/'noc-api'
    if Path('/proc',str(pid),'exe').resolve() != binary:
        parser.error('owned actual API process executable does not match')
    stat = Path('/proc',str(pid),'stat').read_text()
    start_ticks = stat[stat.rindex(') ')+2:].split()[19]
    matches = re.findall(r'native SENTINEL direct TLS listener starting address=(127\.0\.0\.1:[0-9]+)', (runtime/'standalone-api.log').read_text())
    if len(matches) != 1:
        parser.error('one exact owned native listener required')
    host, port = matches[0].split(':')
    identity = json.loads((runtime/'identity/identity.json').read_text())
    enrollment = identity['enrollment']
    anonymous = ssl.create_default_context(cafile=str(runtime/'api-ca.pem'))
    authenticated = ssl.create_default_context(cafile=str(runtime/'api-ca.pem'))
    for context in (anonymous, authenticated):
        context.minimum_version = ssl.TLSVersion.TLSv1_3
    cases = []
    with tempfile.TemporaryDirectory(prefix='denial-', dir=runtime) as directory:
        cert, key = Path(directory)/'cert.pem', Path(directory)/'key.pem'
        cert.write_text(enrollment['certificate_pem']); cert.chmod(0o600)
        key.write_text(identity['private_key_pem']); key.chmod(0o600)
        authenticated.load_cert_chain(cert, key)
        prefix = '/api/v1/sentinel/'+enrollment['workspace_id']+'/agents/'+enrollment['agent_id']
        body = {'source_id':enrollment['source_id'], 'events':[{'event_id':'labelled-denied-probe', 'raw_message':'labelled development denied probe'}]}
        def request(label, context, path, expected, method='POST', headers=None, payload=body):
            connection = http.client.HTTPSConnection(host, int(port), timeout=10, context=context)
            try:
                connection.request(method, path, body=json.dumps(payload), headers={'Content-Type':'application/json', **(headers or {})})
                response = connection.getresponse()
                raw = response.read(65536)
                cases.append({'case':label, 'expected':expected, 'actual':response.status, 'response_sha256':hashlib.sha256(raw).hexdigest(), 'passed':response.status in expected})
            finally:
                connection.close()
        request('anonymous native log denial', anonymous, prefix+'/logs', [401])
        request('forged identity headers confer no native authority', anonymous, prefix+'/logs', [401], headers={'X-Sentinel-Agent-ID':enrollment['agent_id'], 'X-Forwarded-Client-Cert':enrollment['certificate_pem'].replace('\n',' ')})
        foreign = prefix.replace(enrollment['workspace_id'],'10000000-0000-4000-8000-000000000002')
        request('same current certificate missing workspace denial', authenticated, foreign+'/logs', [401,404])
        wrong = dict(body,source_id='10000000-0000-4000-8000-000000000002')
        request('same current certificate foreign source denial', authenticated, prefix+'/logs', [401], payload=wrong)
        request('operator routes unavailable on native listener', authenticated, '/api/v1/workspaces/'+enrollment['workspace_id']+'/sentinel', [404], method='GET')
    passed = all(case['passed'] for case in cases)
    record = {'format':'aether/sentinel-standalone-direct-denials/v1', 'status':'passed' if passed else 'failed', 'scope':'five separate direct requests to actual owned non-race API native listener; no relay, no accepted original; affects normalized profiling query totals; not operating IdP/production qualification', 'api_pid':pid, 'api_start_ticks':start_ticks, 'api_binary_sha256':hashlib.sha256(binary.read_bytes()).hexdigest(), 'script_sha256':hashlib.sha256(Path(__file__).read_bytes()).hexdigest(), 'cases':cases}
    output.write_text(json.dumps(record,indent=2)+'\n')
    print(json.dumps({'status':record['status'], 'cases':len(cases), 'artifact':str(output.relative_to(ROOT))}))
    return 0 if passed else 1

if __name__ == '__main__':
    raise SystemExit(main())
