"""Checkpoint payload versions; signatures retain their existing outer domain."""


def add_checkpoint_payloads(contract, current_schema):
    schemas = contract['components']['schemas']
    uuid = {'type': 'string', 'format': 'uuid'}
    digest = {'type': 'string', 'pattern': '^[a-f0-9]{64}$'}
    text = lambda limit: {'type': 'string', 'maxLength': limit}
    obj = lambda properties: {'type': 'object', 'additionalProperties': False,
                              'required': list(properties), 'properties': properties}
    ref = lambda name: {'$ref': '#/components/schemas/' + name}
    array = lambda item, limit: {'type': 'array', 'items': item, 'maxItems': limit}
    retained = {'anyOf': [array({'type': 'object'}, 20000), {'type': 'null'}]}
    schemas['EvidenceTopologyConnector'] = obj({
        'connector_id': uuid, 'site': text(256), 'state': text(128),
        'profiles': array({'allOf': [ref('TopologyProfile'), {'properties': {
            'version': {'maximum': 3}, 'history': {'minItems': 1, 'maxItems': 3},
        }}]}, 50),
    })
    schemas['EvidenceTopologyConnector']['description'] = (
        'Complete connector-ID-sorted workspace census, including explicit empty '
        'profile arrays. Profile IDs are sorted; full immutable definition and '
        'legal governance history are retained. At most1000 profiles/workspace '
        'and3 history entries/profile. Source/site/state and historical actor '
        'identities must match existing restored dependencies; this is not a '
        'connector replacement or permission to restore credentials.'
    )
    properties = {
        'schema_version': {'const': 1},
        'database_schema': {'enum': list(range(18, current_schema + 1))},
        'installation_id': uuid, 'capture_id': uuid,
        'captured_at': {'type': 'string', 'format': 'date-time'},
        'captured_by': uuid, 'reason': {'type': 'string', 'minLength': 1, 'maxLength': 4000},
        'source_cursor': {'type': 'integer', 'minimum': 0},
        'workspace': obj({'id': uuid, 'name': text(256),
                          'state': {'enum': ['active', 'suspended', 'archived']},
                          'version': {'type': 'integer', 'minimum': 1},
                          'archived_at': {'type': 'string'},
                          'retention_until': {'type': 'string'}}),
        'members': array(obj({'user_id': uuid, 'identity_hash': digest,
                              'active': {'type': 'boolean'},
                              'role': {'enum': ['admin', 'lead', 'engineer', 'operator', 'auditor', 'viewer']},
                              'sites': array(text(256), 100)}), 20000),
        'credentials': {'anyOf': [array(obj({'connector_id': uuid, 'active': {'type': 'boolean'}}), 20000), {'type': 'null'}]},
        **{section: retained for section in ('policies', 'holds', 'runs', 'history', 'ledger')},
    }
    schemas['EvidenceCheckpointPayload1'] = obj(properties)
    schemas['EvidenceCheckpointPayload1']['description'] = (
        'Retained historical payload. topology_connectors must be absent, '
        'including null. Cannot reconcile a profile-bearing restored target. '
        'Canonical historical bytes and signatures remain unchanged.'
    )
    schemas['EvidenceCheckpointPayload2'] = obj({
        **properties, 'schema_version': {'const': 2},
        'database_schema': {'enum': list(range(31, current_schema + 1))},
        'topology_connectors': array(ref('EvidenceTopologyConnector'), 20000),
    })
    schemas['EvidenceCheckpointPayload2']['description'] = (
        'Current complete unsigned capture for separate offline signing. '
        'topology_connectors is required and non-null, including an explicit[] '
        'for an empty census. Existing source/envelope schemas and signing '
        'domain remain1. All sections combined, including connectors/profiles/'
        'history, must fit20000 records and16MiB; capture refuses partial export. '
        'Unsupported database versions, invalid definitions/hashes/history/'
        'chronology/dependencies fail server validation. No operational release.'
    )
    schemas['EvidenceCheckpointSource']['properties']['payload'] = {
        'oneOf': [ref('EvidenceCheckpointPayload1'), ref('EvidenceCheckpointPayload2')],
    }
    operation = contract['paths']['/api/v1/workspaces/{ws}/retention/checkpoints']['post']
    operation['description'] += (
        ' Current captures use payload schema2 with the complete sorted '
        'topology_connectors census (connector_id/site/state/profiles), including '
        'empty arrays and full retained governance histories. Legacy payload1 '
        'remains historical/topology-free and cannot establish latest profiles. '
        'See ADR-037 and docs/TOPOLOGY_NEIGHBORS_API.md.'
    )
