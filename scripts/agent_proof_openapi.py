"""Document existing body-signed collector authentication without claiming cookies."""


def add_agent_proof_api(contract):
    routes = {
        '/api/v1/workspaces/{ws}/osquery/agent/submissions': ('osquery', 'aether-osquery-agent/1', 'OsqueryAgentEnvelope'),
        '/api/v1/workspaces/{ws}/zeek/sensor-submissions': ('zeek', 'aether-zeek-sensor/1', 'ZeekSensorEnvelope'),
    }
    for path, (domain, wire_format, name) in routes.items():
        properties = {
            'format': {'const': wire_format}, 'domain': {'const': domain},
            **{key: {'type': 'string', 'minLength': 1} for key in ('host_key', 'key_id', 'pack_id')},
            'pack_revision': {'type': 'integer', 'minimum': 1},
            'sequence': {'type': 'integer', 'minimum': 1},
            **{key: {'type': 'string', 'pattern': '^[0-9a-f]{64}$'} for key in ('pack_hash', 'payload_sha256')},
            'nonce': {'type': 'string', 'pattern': '^[0-9a-f]{32}$'},
            **{key: {'type': 'string', 'format': 'date-time'} for key in ('issued_at', 'expires_at')},
            'payload_base64': {'type': 'string', 'contentEncoding': 'base64', 'minLength': 4,
                               'maxLength': 699052, 'description': 'At most 512 KiB of decoded signed run payload.'},
            'signature': {'type': 'string', 'contentEncoding': 'base64', 'minLength': 88, 'maxLength': 88},
        }
        contract['components']['schemas'][name] = {
            'type': 'object', 'additionalProperties': False,
            'required': list(properties), 'properties': properties,
        }
        operation = contract['paths'][path]['post']
        # OpenAPI has no body-signature security-scheme type. Explicitly remove
        # inherited session security and declare the existing proof requirement.
        operation['security'] = []
        operation['x-authentication'] = {
            'type': 'ed25519-envelope', 'domain': domain, 'minimum_tls': '1.3',
            'session_credentials': False, 'max_envelope_bytes': 1048576,
        }
        operation['requestBody'] = {
            'required': True, 'content': {'application/json': {'schema': {'$ref': '#/components/schemas/' + name}}},
        }
