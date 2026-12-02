"""Preserved implemented dashboard contracts, formerly missing from regeneration.

The published contract and backend/internal/platform/dashboards.go retain the
shared-view version2 authority and data contracts. This helper keeps those routes
reproducible when another family is added; it does not introduce product behavior.
"""

DASHBOARD_PATHS = {'/api/v1/workspaces/{ws}/dashboards': {'get': {'operationId': 'dashboardViews',
                                                'description': 'Governed version-2 dashboard '
                                                               'definitions on retained shared-view '
                                                               'storage. Combined queue/dashboard '
                                                               'budget100 retained definitions and200 '
                                                               'revisions each. Current identity, '
                                                               'workspace/site visibility and '
                                                               'owner/lead authority rechecked under '
                                                               'transaction locks. Site definitions '
                                                               'restrict operational queries to that '
                                                               'site even for workspace-wide readers. '
                                                               'Old queue routes exclude dashboard '
                                                               'definitions. No cached data or '
                                                               'arbitrary SQL/scripts. See ADR-031.',
                                                'parameters': [{'name': 'ws',
                                                                'in': 'path',
                                                                'required': True,
                                                                'schema': {'type': 'string',
                                                                           'format': 'uuid'}},
                                                               {'name': 'state',
                                                                'in': 'query',
                                                                'required': False,
                                                                'schema': {'enum': ['active',
                                                                                    'retired',
                                                                                    'all'],
                                                                           'default': 'active'}}],
                                                'security': [{'session': []}],
                                                'responses': {'200': {'description': 'Successful '
                                                                                     'operation',
                                                                      'content': {'application/json': {'schema': {'type': 'object',
                                                                                                                  'properties': {'items': {'type': 'array',
                                                                                                                                           'maxItems': 100,
                                                                                                                                           'items': {'$ref': '#/components/schemas/Dashboard'}},
                                                                                                                                 'limit': {'const': 100},
                                                                                                                                 'complete': {'const': True},
                                                                                                                                 'as_of': {'type': 'string',
                                                                                                                                           'format': 'date-time'}}}}}},
                                                              '400': {'description': 'Invalid request',
                                                                      'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                              '401': {'description': 'Authentication '
                                                                                     'required',
                                                                      'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                              '403': {'description': 'Current '
                                                                                     'role/scope/origin '
                                                                                     'denies operation',
                                                                      'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                              '404': {'description': 'Resource '
                                                                                     'unavailable in '
                                                                                     'current scope',
                                                                      'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                              '500': {'description': 'Application/dependency '
                                                                                     'failure',
                                                                      'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}}}},
                                        'post': {'operationId': 'dashboardcreateDashboard',
                                                 'description': 'Governed version-2 dashboard '
                                                                'definitions on retained shared-view '
                                                                'storage. Combined queue/dashboard '
                                                                'budget100 retained definitions and200 '
                                                                'revisions each. Current identity, '
                                                                'workspace/site visibility and '
                                                                'owner/lead authority rechecked under '
                                                                'transaction locks. Site definitions '
                                                                'restrict operational queries to that '
                                                                'site even for workspace-wide readers. '
                                                                'Old queue routes exclude dashboard '
                                                                'definitions. No cached data or '
                                                                'arbitrary SQL/scripts. See ADR-031.',
                                                 'parameters': [{'name': 'ws',
                                                                 'in': 'path',
                                                                 'required': True,
                                                                 'schema': {'type': 'string',
                                                                            'format': 'uuid'}},
                                                                {'name': 'X-CSRF-Token',
                                                                 'in': 'header',
                                                                 'required': True,
                                                                 'schema': {'type': 'string'}}],
                                                 'security': [{'session': []}],
                                                 'responses': {'200': {'description': 'Successful '
                                                                                      'operation',
                                                                       'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Dashboard'}}}},
                                                               '400': {'description': 'Invalid request',
                                                                       'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                               '401': {'description': 'Authentication '
                                                                                      'required',
                                                                       'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                               '403': {'description': 'Current '
                                                                                      'role/scope/origin '
                                                                                      'denies operation',
                                                                       'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                               '404': {'description': 'Resource '
                                                                                      'unavailable in '
                                                                                      'current scope',
                                                                       'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                               '500': {'description': 'Application/dependency '
                                                                                      'failure',
                                                                       'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                               '409': {'description': 'Name or '
                                                                                      'lifecycle '
                                                                                      'conflict',
                                                                       'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                               '412': {'description': 'Current revision '
                                                                                      'changed; '
                                                                                      'preserve draft '
                                                                                      'and explicitly '
                                                                                      'reload',
                                                                       'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                               '413': {'description': 'Request or '
                                                                                      'retained-view/revision '
                                                                                      'budget exceeded',
                                                                       'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}}},
                                                 'requestBody': {'required': True,
                                                                 'content': {'application/json': {'schema': {'$ref': '#/components/schemas/DashboardWrite'}}}}}},
 '/api/v1/workspaces/{ws}/dashboards/{id}': {'get': {'operationId': 'dashboardView',
                                                     'description': 'Governed version-2 dashboard '
                                                                    'definitions on retained '
                                                                    'shared-view storage. Combined '
                                                                    'queue/dashboard budget100 retained '
                                                                    'definitions and200 revisions each. '
                                                                    'Current identity, workspace/site '
                                                                    'visibility and owner/lead '
                                                                    'authority rechecked under '
                                                                    'transaction locks. Site '
                                                                    'definitions restrict operational '
                                                                    'queries to that site even for '
                                                                    'workspace-wide readers. Old queue '
                                                                    'routes exclude dashboard '
                                                                    'definitions. No cached data or '
                                                                    'arbitrary SQL/scripts. See '
                                                                    'ADR-031.',
                                                     'parameters': [{'name': 'ws',
                                                                     'in': 'path',
                                                                     'required': True,
                                                                     'schema': {'type': 'string',
                                                                                'format': 'uuid'}},
                                                                    {'name': 'id',
                                                                     'in': 'path',
                                                                     'required': True,
                                                                     'schema': {'type': 'string',
                                                                                'format': 'uuid'}}],
                                                     'security': [{'session': []}],
                                                     'responses': {'200': {'description': 'Successful '
                                                                                          'operation',
                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Dashboard'}}}},
                                                                   '400': {'description': 'Invalid '
                                                                                          'request',
                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                   '401': {'description': 'Authentication '
                                                                                          'required',
                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                   '403': {'description': 'Current '
                                                                                          'role/scope/origin '
                                                                                          'denies '
                                                                                          'operation',
                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                   '404': {'description': 'Resource '
                                                                                          'unavailable '
                                                                                          'in current '
                                                                                          'scope',
                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                   '500': {'description': 'Application/dependency '
                                                                                          'failure',
                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}}}},
                                             'patch': {'operationId': 'dashboardupdateDashboard',
                                                       'description': 'Governed version-2 dashboard '
                                                                      'definitions on retained '
                                                                      'shared-view storage. Combined '
                                                                      'queue/dashboard budget100 '
                                                                      'retained definitions and200 '
                                                                      'revisions each. Current '
                                                                      'identity, workspace/site '
                                                                      'visibility and owner/lead '
                                                                      'authority rechecked under '
                                                                      'transaction locks. Site '
                                                                      'definitions restrict operational '
                                                                      'queries to that site even for '
                                                                      'workspace-wide readers. Old '
                                                                      'queue routes exclude dashboard '
                                                                      'definitions. No cached data or '
                                                                      'arbitrary SQL/scripts. See '
                                                                      'ADR-031.',
                                                       'parameters': [{'name': 'ws',
                                                                       'in': 'path',
                                                                       'required': True,
                                                                       'schema': {'type': 'string',
                                                                                  'format': 'uuid'}},
                                                                      {'name': 'id',
                                                                       'in': 'path',
                                                                       'required': True,
                                                                       'schema': {'type': 'string',
                                                                                  'format': 'uuid'}},
                                                                      {'name': 'X-CSRF-Token',
                                                                       'in': 'header',
                                                                       'required': True,
                                                                       'schema': {'type': 'string'}},
                                                                      {'name': 'If-Match',
                                                                       'in': 'header',
                                                                       'required': True,
                                                                       'schema': {'type': 'string',
                                                                                  'description': 'Current '
                                                                                                 'positive '
                                                                                                 'decimal '
                                                                                                 'view '
                                                                                                 'revision, '
                                                                                                 'optionally '
                                                                                                 'quoted.'}}],
                                                       'security': [{'session': []}],
                                                       'responses': {'200': {'description': 'Successful '
                                                                                            'operation',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Dashboard'}}}},
                                                                     '400': {'description': 'Invalid '
                                                                                            'request',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                     '401': {'description': 'Authentication '
                                                                                            'required',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                     '403': {'description': 'Current '
                                                                                            'role/scope/origin '
                                                                                            'denies '
                                                                                            'operation',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                     '404': {'description': 'Resource '
                                                                                            'unavailable '
                                                                                            'in current '
                                                                                            'scope',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                     '500': {'description': 'Application/dependency '
                                                                                            'failure',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                     '409': {'description': 'Name or '
                                                                                            'lifecycle '
                                                                                            'conflict',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                     '412': {'description': 'Current '
                                                                                            'revision '
                                                                                            'changed; '
                                                                                            'preserve '
                                                                                            'draft and '
                                                                                            'explicitly '
                                                                                            'reload',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                     '413': {'description': 'Request or '
                                                                                            'retained-view/revision '
                                                                                            'budget '
                                                                                            'exceeded',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                     '428': {'description': 'Current '
                                                                                            'view '
                                                                                            'version '
                                                                                            'required',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}}},
                                                       'requestBody': {'required': True,
                                                                       'content': {'application/json': {'schema': {'$ref': '#/components/schemas/DashboardWrite'}}}}}},
 '/api/v1/workspaces/{ws}/dashboards/{id}/retire': {'post': {'operationId': 'dashboardViewRetire',
                                                             'description': 'Governed version-2 '
                                                                            'dashboard definitions on '
                                                                            'retained shared-view '
                                                                            'storage. Combined '
                                                                            'queue/dashboard budget100 '
                                                                            'retained definitions '
                                                                            'and200 revisions each. '
                                                                            'Current identity, '
                                                                            'workspace/site visibility '
                                                                            'and owner/lead authority '
                                                                            'rechecked under '
                                                                            'transaction locks. Site '
                                                                            'definitions restrict '
                                                                            'operational queries to '
                                                                            'that site even for '
                                                                            'workspace-wide readers. '
                                                                            'Old queue routes exclude '
                                                                            'dashboard definitions. No '
                                                                            'cached data or arbitrary '
                                                                            'SQL/scripts. See ADR-031.',
                                                             'parameters': [{'name': 'ws',
                                                                             'in': 'path',
                                                                             'required': True,
                                                                             'schema': {'type': 'string',
                                                                                        'format': 'uuid'}},
                                                                            {'name': 'id',
                                                                             'in': 'path',
                                                                             'required': True,
                                                                             'schema': {'type': 'string',
                                                                                        'format': 'uuid'}},
                                                                            {'name': 'X-CSRF-Token',
                                                                             'in': 'header',
                                                                             'required': True,
                                                                             'schema': {'type': 'string'}},
                                                                            {'name': 'If-Match',
                                                                             'in': 'header',
                                                                             'required': True,
                                                                             'schema': {'type': 'string',
                                                                                        'description': 'Current '
                                                                                                       'positive '
                                                                                                       'decimal '
                                                                                                       'view '
                                                                                                       'revision, '
                                                                                                       'optionally '
                                                                                                       'quoted.'}}],
                                                             'security': [{'session': []}],
                                                             'responses': {'200': {'description': 'Successful '
                                                                                                  'operation',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Dashboard'}}}},
                                                                           '400': {'description': 'Invalid '
                                                                                                  'request',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                           '401': {'description': 'Authentication '
                                                                                                  'required',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                           '403': {'description': 'Current '
                                                                                                  'role/scope/origin '
                                                                                                  'denies '
                                                                                                  'operation',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                           '404': {'description': 'Resource '
                                                                                                  'unavailable '
                                                                                                  'in '
                                                                                                  'current '
                                                                                                  'scope',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                           '500': {'description': 'Application/dependency '
                                                                                                  'failure',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                           '409': {'description': 'Name '
                                                                                                  'or '
                                                                                                  'lifecycle '
                                                                                                  'conflict',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                           '412': {'description': 'Current '
                                                                                                  'revision '
                                                                                                  'changed; '
                                                                                                  'preserve '
                                                                                                  'draft '
                                                                                                  'and '
                                                                                                  'explicitly '
                                                                                                  'reload',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                           '413': {'description': 'Request '
                                                                                                  'or '
                                                                                                  'retained-view/revision '
                                                                                                  'budget '
                                                                                                  'exceeded',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                           '428': {'description': 'Current '
                                                                                                  'view '
                                                                                                  'version '
                                                                                                  'required',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}}},
                                                             'requestBody': {'required': True,
                                                                             'content': {'application/json': {'schema': {'type': 'object',
                                                                                                                         'additionalProperties': False,
                                                                                                                         'required': ['reason'],
                                                                                                                         'properties': {'reason': {'type': 'string',
                                                                                                                                                   'minLength': 1,
                                                                                                                                                   'maxLength': 2000}}}}}}}},
 '/api/v1/workspaces/{ws}/dashboards/{id}/restore': {'post': {'operationId': 'dashboardViewRestore',
                                                              'description': 'Governed version-2 '
                                                                             'dashboard definitions on '
                                                                             'retained shared-view '
                                                                             'storage. Combined '
                                                                             'queue/dashboard budget100 '
                                                                             'retained definitions '
                                                                             'and200 revisions each. '
                                                                             'Current identity, '
                                                                             'workspace/site visibility '
                                                                             'and owner/lead authority '
                                                                             'rechecked under '
                                                                             'transaction locks. Site '
                                                                             'definitions restrict '
                                                                             'operational queries to '
                                                                             'that site even for '
                                                                             'workspace-wide readers. '
                                                                             'Old queue routes exclude '
                                                                             'dashboard definitions. No '
                                                                             'cached data or arbitrary '
                                                                             'SQL/scripts. See ADR-031.',
                                                              'parameters': [{'name': 'ws',
                                                                              'in': 'path',
                                                                              'required': True,
                                                                              'schema': {'type': 'string',
                                                                                         'format': 'uuid'}},
                                                                             {'name': 'id',
                                                                              'in': 'path',
                                                                              'required': True,
                                                                              'schema': {'type': 'string',
                                                                                         'format': 'uuid'}},
                                                                             {'name': 'X-CSRF-Token',
                                                                              'in': 'header',
                                                                              'required': True,
                                                                              'schema': {'type': 'string'}},
                                                                             {'name': 'If-Match',
                                                                              'in': 'header',
                                                                              'required': True,
                                                                              'schema': {'type': 'string',
                                                                                         'description': 'Current '
                                                                                                        'positive '
                                                                                                        'decimal '
                                                                                                        'view '
                                                                                                        'revision, '
                                                                                                        'optionally '
                                                                                                        'quoted.'}}],
                                                              'security': [{'session': []}],
                                                              'responses': {'200': {'description': 'Successful '
                                                                                                   'operation',
                                                                                    'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Dashboard'}}}},
                                                                            '400': {'description': 'Invalid '
                                                                                                   'request',
                                                                                    'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                            '401': {'description': 'Authentication '
                                                                                                   'required',
                                                                                    'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                            '403': {'description': 'Current '
                                                                                                   'role/scope/origin '
                                                                                                   'denies '
                                                                                                   'operation',
                                                                                    'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                            '404': {'description': 'Resource '
                                                                                                   'unavailable '
                                                                                                   'in '
                                                                                                   'current '
                                                                                                   'scope',
                                                                                    'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                            '500': {'description': 'Application/dependency '
                                                                                                   'failure',
                                                                                    'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                            '409': {'description': 'Name '
                                                                                                   'or '
                                                                                                   'lifecycle '
                                                                                                   'conflict',
                                                                                    'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                            '412': {'description': 'Current '
                                                                                                   'revision '
                                                                                                   'changed; '
                                                                                                   'preserve '
                                                                                                   'draft '
                                                                                                   'and '
                                                                                                   'explicitly '
                                                                                                   'reload',
                                                                                    'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                            '413': {'description': 'Request '
                                                                                                   'or '
                                                                                                   'retained-view/revision '
                                                                                                   'budget '
                                                                                                   'exceeded',
                                                                                    'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                            '428': {'description': 'Current '
                                                                                                   'view '
                                                                                                   'version '
                                                                                                   'required',
                                                                                    'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}}},
                                                              'requestBody': {'required': True,
                                                                              'content': {'application/json': {'schema': {'type': 'object',
                                                                                                                          'additionalProperties': False,
                                                                                                                          'required': ['reason'],
                                                                                                                          'properties': {'reason': {'type': 'string',
                                                                                                                                                    'minLength': 1,
                                                                                                                                                    'maxLength': 2000}}}}}}}},
 '/api/v1/workspaces/{ws}/dashboards/{id}/transfer-owner': {'post': {'operationId': 'dashboardViewTransferOwner',
                                                                     'description': 'Governed version-2 '
                                                                                    'dashboard '
                                                                                    'definitions on '
                                                                                    'retained '
                                                                                    'shared-view '
                                                                                    'storage. Combined '
                                                                                    'queue/dashboard '
                                                                                    'budget100 retained '
                                                                                    'definitions and200 '
                                                                                    'revisions each. '
                                                                                    'Current identity, '
                                                                                    'workspace/site '
                                                                                    'visibility and '
                                                                                    'owner/lead '
                                                                                    'authority '
                                                                                    'rechecked under '
                                                                                    'transaction locks. '
                                                                                    'Site definitions '
                                                                                    'restrict '
                                                                                    'operational '
                                                                                    'queries to that '
                                                                                    'site even for '
                                                                                    'workspace-wide '
                                                                                    'readers. Old queue '
                                                                                    'routes exclude '
                                                                                    'dashboard '
                                                                                    'definitions. No '
                                                                                    'cached data or '
                                                                                    'arbitrary '
                                                                                    'SQL/scripts. See '
                                                                                    'ADR-031.',
                                                                     'parameters': [{'name': 'ws',
                                                                                     'in': 'path',
                                                                                     'required': True,
                                                                                     'schema': {'type': 'string',
                                                                                                'format': 'uuid'}},
                                                                                    {'name': 'id',
                                                                                     'in': 'path',
                                                                                     'required': True,
                                                                                     'schema': {'type': 'string',
                                                                                                'format': 'uuid'}},
                                                                                    {'name': 'X-CSRF-Token',
                                                                                     'in': 'header',
                                                                                     'required': True,
                                                                                     'schema': {'type': 'string'}},
                                                                                    {'name': 'If-Match',
                                                                                     'in': 'header',
                                                                                     'required': True,
                                                                                     'schema': {'type': 'string',
                                                                                                'description': 'Current '
                                                                                                               'positive '
                                                                                                               'decimal '
                                                                                                               'view '
                                                                                                               'revision, '
                                                                                                               'optionally '
                                                                                                               'quoted.'}}],
                                                                     'security': [{'session': []}],
                                                                     'responses': {'200': {'description': 'Successful '
                                                                                                          'operation',
                                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Dashboard'}}}},
                                                                                   '400': {'description': 'Invalid '
                                                                                                          'request',
                                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                                   '401': {'description': 'Authentication '
                                                                                                          'required',
                                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                                   '403': {'description': 'Current '
                                                                                                          'role/scope/origin '
                                                                                                          'denies '
                                                                                                          'operation',
                                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                                   '404': {'description': 'Resource '
                                                                                                          'unavailable '
                                                                                                          'in '
                                                                                                          'current '
                                                                                                          'scope',
                                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                                   '500': {'description': 'Application/dependency '
                                                                                                          'failure',
                                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                                   '409': {'description': 'Name '
                                                                                                          'or '
                                                                                                          'lifecycle '
                                                                                                          'conflict',
                                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                                   '412': {'description': 'Current '
                                                                                                          'revision '
                                                                                                          'changed; '
                                                                                                          'preserve '
                                                                                                          'draft '
                                                                                                          'and '
                                                                                                          'explicitly '
                                                                                                          'reload',
                                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                                   '413': {'description': 'Request '
                                                                                                          'or '
                                                                                                          'retained-view/revision '
                                                                                                          'budget '
                                                                                                          'exceeded',
                                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                                   '428': {'description': 'Current '
                                                                                                          'view '
                                                                                                          'version '
                                                                                                          'required',
                                                                                           'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}}},
                                                                     'requestBody': {'required': True,
                                                                                     'content': {'application/json': {'schema': {'type': 'object',
                                                                                                                                 'additionalProperties': False,
                                                                                                                                 'required': ['reason',
                                                                                                                                              'owner_id'],
                                                                                                                                 'properties': {'reason': {'type': 'string',
                                                                                                                                                           'minLength': 1,
                                                                                                                                                           'maxLength': 2000},
                                                                                                                                                'owner_id': {'type': 'string',
                                                                                                                                                             'format': 'uuid'}}}}}}}},
 '/api/v1/workspaces/{ws}/dashboards/{id}/apply': {'post': {'operationId': 'dashboardViewApply',
                                                            'description': 'Governed version-2 '
                                                                           'dashboard definitions on '
                                                                           'retained shared-view '
                                                                           'storage. Combined '
                                                                           'queue/dashboard budget100 '
                                                                           'retained definitions and200 '
                                                                           'revisions each. Current '
                                                                           'identity, workspace/site '
                                                                           'visibility and owner/lead '
                                                                           'authority rechecked under '
                                                                           'transaction locks. Site '
                                                                           'definitions restrict '
                                                                           'operational queries to that '
                                                                           'site even for '
                                                                           'workspace-wide readers. Old '
                                                                           'queue routes exclude '
                                                                           'dashboard definitions. No '
                                                                           'cached data or arbitrary '
                                                                           'SQL/scripts. See ADR-031.',
                                                            'parameters': [{'name': 'ws',
                                                                            'in': 'path',
                                                                            'required': True,
                                                                            'schema': {'type': 'string',
                                                                                       'format': 'uuid'}},
                                                                           {'name': 'id',
                                                                            'in': 'path',
                                                                            'required': True,
                                                                            'schema': {'type': 'string',
                                                                                       'format': 'uuid'}},
                                                                           {'name': 'X-CSRF-Token',
                                                                            'in': 'header',
                                                                            'required': True,
                                                                            'schema': {'type': 'string'}},
                                                                           {'name': 'If-Match',
                                                                            'in': 'header',
                                                                            'required': True,
                                                                            'schema': {'type': 'string',
                                                                                       'description': 'Current '
                                                                                                      'positive '
                                                                                                      'decimal '
                                                                                                      'view '
                                                                                                      'revision, '
                                                                                                      'optionally '
                                                                                                      'quoted.'}}],
                                                            'security': [{'session': []}],
                                                            'responses': {'200': {'description': 'Successful '
                                                                                                 'operation',
                                                                                  'content': {'application/json': {'schema': {'type': 'object',
                                                                                                                              'additionalProperties': False,
                                                                                                                              'required': ['id',
                                                                                                                                           'version',
                                                                                                                                           'workspace_id',
                                                                                                                                           'definition',
                                                                                                                                           'as_of'],
                                                                                                                              'properties': {'id': {'type': 'string',
                                                                                                                                                    'format': 'uuid'},
                                                                                                                                             'workspace_id': {'type': 'string',
                                                                                                                                                              'format': 'uuid'},
                                                                                                                                             'version': {'type': 'integer',
                                                                                                                                                         'minimum': 1,
                                                                                                                                                         'maximum': 200},
                                                                                                                                             'definition': {'$ref': '#/components/schemas/DashboardDefinition'},
                                                                                                                                             'as_of': {'type': 'string',
                                                                                                                                                       'format': 'date-time'}}}}}},
                                                                          '400': {'description': 'Invalid '
                                                                                                 'request',
                                                                                  'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                          '401': {'description': 'Authentication '
                                                                                                 'required',
                                                                                  'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                          '403': {'description': 'Current '
                                                                                                 'role/scope/origin '
                                                                                                 'denies '
                                                                                                 'operation',
                                                                                  'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                          '404': {'description': 'Resource '
                                                                                                 'unavailable '
                                                                                                 'in '
                                                                                                 'current '
                                                                                                 'scope',
                                                                                  'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                          '500': {'description': 'Application/dependency '
                                                                                                 'failure',
                                                                                  'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                          '409': {'description': 'Name '
                                                                                                 'or '
                                                                                                 'lifecycle '
                                                                                                 'conflict',
                                                                                  'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                          '412': {'description': 'Current '
                                                                                                 'revision '
                                                                                                 'changed; '
                                                                                                 'preserve '
                                                                                                 'draft '
                                                                                                 'and '
                                                                                                 'explicitly '
                                                                                                 'reload',
                                                                                  'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                          '413': {'description': 'Request '
                                                                                                 'or '
                                                                                                 'retained-view/revision '
                                                                                                 'budget '
                                                                                                 'exceeded',
                                                                                  'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                          '428': {'description': 'Current '
                                                                                                 'view '
                                                                                                 'version '
                                                                                                 'required',
                                                                                  'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}}},
                                                            'requestBody': {'required': True,
                                                                            'content': {'application/json': {'schema': {'type': 'object',
                                                                                                                        'additionalProperties': False,
                                                                                                                        'required': [],
                                                                                                                        'properties': {}}}}}}},
 '/api/v1/workspaces/{ws}/dashboards/{id}/history': {'get': {'operationId': 'dashboardViewHistory',
                                                             'description': 'Governed version-2 '
                                                                            'dashboard definitions on '
                                                                            'retained shared-view '
                                                                            'storage. Combined '
                                                                            'queue/dashboard budget100 '
                                                                            'retained definitions '
                                                                            'and200 revisions each. '
                                                                            'Current identity, '
                                                                            'workspace/site visibility '
                                                                            'and owner/lead authority '
                                                                            'rechecked under '
                                                                            'transaction locks. Site '
                                                                            'definitions restrict '
                                                                            'operational queries to '
                                                                            'that site even for '
                                                                            'workspace-wide readers. '
                                                                            'Old queue routes exclude '
                                                                            'dashboard definitions. No '
                                                                            'cached data or arbitrary '
                                                                            'SQL/scripts. See ADR-031.',
                                                             'parameters': [{'name': 'ws',
                                                                             'in': 'path',
                                                                             'required': True,
                                                                             'schema': {'type': 'string',
                                                                                        'format': 'uuid'}},
                                                                            {'name': 'id',
                                                                             'in': 'path',
                                                                             'required': True,
                                                                             'schema': {'type': 'string',
                                                                                        'format': 'uuid'}},
                                                                            {'name': 'before_version',
                                                                             'in': 'query',
                                                                             'required': False,
                                                                             'schema': {'type': 'integer',
                                                                                        'minimum': 1,
                                                                                        'maximum': 201}}],
                                                             'security': [{'session': []}],
                                                             'responses': {'200': {'description': 'Successful '
                                                                                                  'operation',
                                                                                   'content': {'application/json': {'schema': {'type': 'object',
                                                                                                                               'properties': {'items': {'type': 'array',
                                                                                                                                                        'maxItems': 20,
                                                                                                                                                        'items': {'$ref': '#/components/schemas/Dashboard'}},
                                                                                                                                              'current_version': {'type': 'integer'},
                                                                                                                                              'next_before_version': {'type': 'integer',
                                                                                                                                                                      'minimum': 0,
                                                                                                                                                                      'maximum': 200},
                                                                                                                                              'as_of': {'type': 'string',
                                                                                                                                                        'format': 'date-time'}}}}}},
                                                                           '400': {'description': 'Invalid '
                                                                                                  'request',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                           '401': {'description': 'Authentication '
                                                                                                  'required',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                           '403': {'description': 'Current '
                                                                                                  'role/scope/origin '
                                                                                                  'denies '
                                                                                                  'operation',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                           '404': {'description': 'Resource '
                                                                                                  'unavailable '
                                                                                                  'in '
                                                                                                  'current '
                                                                                                  'scope',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                           '500': {'description': 'Application/dependency '
                                                                                                  'failure',
                                                                                   'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}}}}},
 '/api/v1/workspaces/{ws}/dashboards/{id}/{action}': {'post': {'operationId': 'dashboardViewAction',
                                                               'description': 'Governed version-2 '
                                                                              'dashboard definitions on '
                                                                              'retained shared-view '
                                                                              'storage. Combined '
                                                                              'queue/dashboard '
                                                                              'budget100 retained '
                                                                              'definitions and200 '
                                                                              'revisions each. Current '
                                                                              'identity, workspace/site '
                                                                              'visibility and '
                                                                              'owner/lead authority '
                                                                              'rechecked under '
                                                                              'transaction locks. Site '
                                                                              'definitions restrict '
                                                                              'operational queries to '
                                                                              'that site even for '
                                                                              'workspace-wide readers. '
                                                                              'Old queue routes exclude '
                                                                              'dashboard definitions. '
                                                                              'No cached data or '
                                                                              'arbitrary SQL/scripts. '
                                                                              'See ADR-031.',
                                                               'parameters': [{'name': 'ws',
                                                                               'in': 'path',
                                                                               'required': True,
                                                                               'schema': {'type': 'string',
                                                                                          'format': 'uuid'}},
                                                                              {'name': 'id',
                                                                               'in': 'path',
                                                                               'required': True,
                                                                               'schema': {'type': 'string',
                                                                                          'format': 'uuid'}},
                                                                              {'name': 'action',
                                                                               'in': 'path',
                                                                               'required': True,
                                                                               'schema': {'enum': ['retire',
                                                                                                   'restore',
                                                                                                   'transfer-owner',
                                                                                                   'apply']}},
                                                                              {'name': 'X-CSRF-Token',
                                                                               'in': 'header',
                                                                               'required': True,
                                                                               'schema': {'type': 'string'}},
                                                                              {'name': 'If-Match',
                                                                               'in': 'header',
                                                                               'required': True,
                                                                               'schema': {'type': 'string',
                                                                                          'description': 'Current '
                                                                                                         'positive '
                                                                                                         'decimal '
                                                                                                         'view '
                                                                                                         'revision, '
                                                                                                         'optionally '
                                                                                                         'quoted.'}}],
                                                               'security': [{'session': []}],
                                                               'responses': {'200': {'description': 'Successful '
                                                                                                    'operation',
                                                                                     'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Dashboard'}}}},
                                                                             '400': {'description': 'Invalid '
                                                                                                    'request',
                                                                                     'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                             '401': {'description': 'Authentication '
                                                                                                    'required',
                                                                                     'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                             '403': {'description': 'Current '
                                                                                                    'role/scope/origin '
                                                                                                    'denies '
                                                                                                    'operation',
                                                                                     'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                             '404': {'description': 'Resource '
                                                                                                    'unavailable '
                                                                                                    'in '
                                                                                                    'current '
                                                                                                    'scope',
                                                                                     'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                             '500': {'description': 'Application/dependency '
                                                                                                    'failure',
                                                                                     'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}}}}},
 '/api/v1/workspaces/{ws}/dashboards/{id}/data': {'get': {'operationId': 'dashboardData',
                                                          'description': 'Governed version-2 dashboard '
                                                                         'definitions on retained '
                                                                         'shared-view storage. Combined '
                                                                         'queue/dashboard budget100 '
                                                                         'retained definitions and200 '
                                                                         'revisions each. Current '
                                                                         'identity, workspace/site '
                                                                         'visibility and owner/lead '
                                                                         'authority rechecked under '
                                                                         'transaction locks. Site '
                                                                         'definitions restrict '
                                                                         'operational queries to that '
                                                                         'site even for workspace-wide '
                                                                         'readers. Old queue routes '
                                                                         'exclude dashboard '
                                                                         'definitions. No cached data '
                                                                         'or arbitrary SQL/scripts. See '
                                                                         'ADR-031. Five-second request '
                                                                         'deadline; each fixed query '
                                                                         'bounded independently. '
                                                                         'Operational reads require '
                                                                         'active workspace/current '
                                                                         'definition and exact '
                                                                         'If-Match. Failure emits no '
                                                                         'widgets, never zero '
                                                                         'placeholders.',
                                                          'parameters': [{'name': 'ws',
                                                                          'in': 'path',
                                                                          'required': True,
                                                                          'schema': {'type': 'string',
                                                                                     'format': 'uuid'}},
                                                                         {'name': 'id',
                                                                          'in': 'path',
                                                                          'required': True,
                                                                          'schema': {'type': 'string',
                                                                                     'format': 'uuid'}},
                                                                         {'name': 'If-Match',
                                                                          'in': 'header',
                                                                          'required': True,
                                                                          'schema': {'type': 'integer',
                                                                                     'minimum': 1,
                                                                                     'maximum': 200}}],
                                                          'security': [{'session': []}],
                                                          'responses': {'200': {'description': 'Complete '
                                                                                               'current-scoped '
                                                                                               'widget '
                                                                                               'projection',
                                                                                'content': {'application/json': {'schema': {'type': 'object',
                                                                                                                            'required': ['id',
                                                                                                                                         'version',
                                                                                                                                         'workspace_id',
                                                                                                                                         'site_scope',
                                                                                                                                         'as_of',
                                                                                                                                         'widgets'],
                                                                                                                            'properties': {'id': {'type': 'string',
                                                                                                                                                  'format': 'uuid'},
                                                                                                                                           'version': {'type': 'integer',
                                                                                                                                                       'minimum': 1,
                                                                                                                                                       'maximum': 200},
                                                                                                                                           'workspace_id': {'type': 'string',
                                                                                                                                                            'format': 'uuid'},
                                                                                                                                           'site_scope': {'type': ['array',
                                                                                                                                                                   'null'],
                                                                                                                                                          'items': {'type': 'string'}},
                                                                                                                                           'as_of': {'type': 'string',
                                                                                                                                                     'format': 'date-time'},
                                                                                                                                           'widgets': {'type': 'array',
                                                                                                                                                       'minItems': 1,
                                                                                                                                                       'maxItems': 12,
                                                                                                                                                       'items': {'type': 'object',
                                                                                                                                                                 'required': ['id',
                                                                                                                                                                              'kind',
                                                                                                                                                                              'capability_version',
                                                                                                                                                                              'source',
                                                                                                                                                                              'status',
                                                                                                                                                                              'as_of',
                                                                                                                                                                              'total',
                                                                                                                                                                              'note'],
                                                                                                                                                                 'properties': {'id': {'type': 'string',
                                                                                                                                                                                       'pattern': '^[a-z][a-z0-9_-]{0,47}$'},
                                                                                                                                                                                'kind': {'enum': ['record_count',
                                                                                                                                                                                                  'attention_list']},
                                                                                                                                                                                'capability_version': {'const': 1},
                                                                                                                                                                                'source': {'enum': ['assets',
                                                                                                                                                                                                    'services',
                                                                                                                                                                                                    'connectors',
                                                                                                                                                                                                    'alerts',
                                                                                                                                                                                                    'incidents',
                                                                                                                                                                                                    'handovers',
                                                                                                                                                                                                    'runbooks',
                                                                                                                                                                                                    'problems',
                                                                                                                                                                                                    'priority_alerts',
                                                                                                                                                                                                    'critical_unacknowledged',
                                                                                                                                                                                                    'active_incidents',
                                                                                                                                                                                                    'monitoring_failures',
                                                                                                                                                                                                    'unacknowledged',
                                                                                                                                                                                                    'unowned',
                                                                                                                                                                                                    'overdue_acknowledgements',
                                                                                                                                                                                                    'failed_pages',
                                                                                                                                                                                                    'stale_collectors',
                                                                                                                                                                                                    'major_incidents',
                                                                                                                                                                                                    'service_health',
                                                                                                                                                                                                    'recent_changes']},
                                                                                                                                                                                'status': {'const': 'available'},
                                                                                                                                                                                'as_of': {'type': 'string',
                                                                                                                                                                                          'format': 'date-time'},
                                                                                                                                                                                'total': {'type': 'integer',
                                                                                                                                                                                          'minimum': 0},
                                                                                                                                                                                'note': {'type': 'string'},
                                                                                                                                                                                'items': {'type': 'array',
                                                                                                                                                                                          'maxItems': 8,
                                                                                                                                                                                          'items': {'type': 'object'}},
                                                                                                                                                                                'limit': {'const': 8},
                                                                                                                                                                                'more_available': {'type': 'boolean'}}}}}}}}},
                                                                        '400': {'description': 'Invalid '
                                                                                               'bounded '
                                                                                               'request',
                                                                                'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                        '401': {'description': 'Authentication '
                                                                                               'required',
                                                                                'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                        '403': {'description': 'Current '
                                                                                               'authority '
                                                                                               'denies '
                                                                                               'operation',
                                                                                'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                        '404': {'description': 'Dashboard '
                                                                                               'unavailable',
                                                                                'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                        '412': {'description': 'Stale '
                                                                                               'dashboard '
                                                                                               'revision',
                                                                                'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                        '428': {'description': 'If-Match '
                                                                                               'revision '
                                                                                               'required',
                                                                                'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                        '500': {'description': 'Projection '
                                                                                               'unavailable; '
                                                                                               'no '
                                                                                               'partial '
                                                                                               'success',
                                                                                'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}}}}},
 '/api/v1/workspaces/{ws}/dashboard-widgets': {'get': {'operationId': 'dashboardWidgetCapabilities',
                                                       'description': 'Authenticated current-scope '
                                                                      'supported widget registry. Count '
                                                                      'and attention-list '
                                                                      'capabilityversion1 only. No '
                                                                      'query parameters.',
                                                       'parameters': [{'name': 'ws',
                                                                       'in': 'path',
                                                                       'required': True,
                                                                       'schema': {'type': 'string',
                                                                                  'format': 'uuid'}}],
                                                       'security': [{'session': []}],
                                                       'responses': {'200': {'description': 'Supported '
                                                                                            'capability '
                                                                                            'versions '
                                                                                            'and '
                                                                                            'budgets',
                                                                             'content': {'application/json': {'schema': {'type': 'object',
                                                                                                                         'required': ['schema_version',
                                                                                                                                      'definition_version',
                                                                                                                                      'max_widgets',
                                                                                                                                      'max_items',
                                                                                                                                      'refresh_seconds',
                                                                                                                                      'capabilities'],
                                                                                                                         'properties': {'schema_version': {'const': 1},
                                                                                                                                        'definition_version': {'const': 2},
                                                                                                                                        'max_widgets': {'const': 12},
                                                                                                                                        'max_items': {'const': 8},
                                                                                                                                        'refresh_seconds': {'type': 'array',
                                                                                                                                                            'items': {'enum': [30,
                                                                                                                                                                               60,
                                                                                                                                                                               120]}},
                                                                                                                                        'capabilities': {'type': 'array',
                                                                                                                                                         'minItems': 2,
                                                                                                                                                         'maxItems': 2,
                                                                                                                                                         'items': {'type': 'object',
                                                                                                                                                                   'required': ['kind',
                                                                                                                                                                                'version',
                                                                                                                                                                                'label',
                                                                                                                                                                                'sources',
                                                                                                                                                                                'note'],
                                                                                                                                                                   'properties': {'kind': {'enum': ['record_count',
                                                                                                                                                                                                    'attention_list']},
                                                                                                                                                                                  'version': {'const': 1},
                                                                                                                                                                                  'label': {'type': 'string'},
                                                                                                                                                                                  'sources': {'type': 'array',
                                                                                                                                                                                              'items': {'type': 'string'}},
                                                                                                                                                                                  'note': {'type': 'string'}}}}}}}}},
                                                                     '400': {'description': 'Invalid '
                                                                                            'bounded '
                                                                                            'request',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                     '401': {'description': 'Authentication '
                                                                                            'required',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                     '403': {'description': 'Current '
                                                                                            'authority '
                                                                                            'denies '
                                                                                            'operation',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                     '404': {'description': 'Dashboard '
                                                                                            'unavailable',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}},
                                                                     '500': {'description': 'Projection '
                                                                                            'unavailable; '
                                                                                            'no partial '
                                                                                            'success',
                                                                             'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Problem'}}}}}}}}

DASHBOARD_SCHEMAS = {'DashboardWidget': {'type': 'object',
                     'additionalProperties': False,
                     'required': ['id', 'kind', 'capability_version', 'source', 'title', 'width'],
                     'properties': {'id': {'type': 'string', 'pattern': '^[a-z][a-z0-9_-]{0,47}$'},
                                    'kind': {'enum': ['record_count', 'attention_list']},
                                    'capability_version': {'const': 1},
                                    'source': {'enum': ['assets',
                                                        'services',
                                                        'connectors',
                                                        'alerts',
                                                        'incidents',
                                                        'handovers',
                                                        'runbooks',
                                                        'problems',
                                                        'priority_alerts',
                                                        'critical_unacknowledged',
                                                        'active_incidents',
                                                        'monitoring_failures',
                                                        'unacknowledged',
                                                        'unowned',
                                                        'overdue_acknowledgements',
                                                        'failed_pages',
                                                        'stale_collectors',
                                                        'major_incidents',
                                                        'service_health',
                                                        'recent_changes']},
                                    'title': {'type': 'string',
                                              'minLength': 1,
                                              'maxLength': 80,
                                              'description': 'Trimmed UTF-8 title without control '
                                                             'characters.'},
                                    'width': {'enum': [1, 2]}},
                     'description': 'Source must belong to the selected capability; widget IDs must be '
                                    'unique in the dashboard.'},
 'DashboardLayout': {'type': 'object',
                     'additionalProperties': False,
                     'required': ['refresh_seconds', 'widgets'],
                     'properties': {'refresh_seconds': {'enum': [30, 60, 120]},
                                    'widgets': {'type': 'array',
                                                'minItems': 1,
                                                'maxItems': 12,
                                                'items': {'$ref': '#/components/schemas/DashboardWidget'}}}},
 'DashboardDefinition': {'type': 'object',
                         'additionalProperties': False,
                         'required': ['schema_version',
                                      'view',
                                      'search',
                                      'filter',
                                      'sort',
                                      'panel_width',
                                      'density',
                                      'dashboard'],
                         'properties': {'schema_version': {'const': 2},
                                        'view': {'const': 'dashboards'},
                                        'search': {'const': ''},
                                        'filter': {'const': 'all'},
                                        'sort': {'const': 'priority'},
                                        'panel_width': {'const': 420},
                                        'density': {'const': 'comfortable'},
                                        'dashboard': {'$ref': '#/components/schemas/DashboardLayout'}}},
 'Dashboard': {'type': 'object',
               'required': ['id',
                            'workspace_id',
                            'version',
                            'name',
                            'site',
                            'state',
                            'owner_id',
                            'definition'],
               'properties': {'id': {'type': 'string', 'format': 'uuid'},
                              'workspace_id': {'type': 'string', 'format': 'uuid'},
                              'version': {'type': 'integer', 'minimum': 1, 'maximum': 200},
                              'name': {'type': 'string', 'minLength': 1, 'maxLength': 80},
                              'site': {'type': 'string', 'maxLength': 256},
                              'state': {'enum': ['active', 'retired']},
                              'owner_id': {'type': 'string', 'format': 'uuid'},
                              'owner_name': {'type': 'string'},
                              'definition': {'$ref': '#/components/schemas/DashboardDefinition'},
                              'changed_by': {'type': 'string', 'format': 'uuid'},
                              'changed_by_name': {'type': 'string'},
                              'change_reason': {'type': 'string'},
                              'created_at': {'type': 'string', 'format': 'date-time'},
                              'updated_at': {'type': 'string', 'format': 'date-time'},
                              'can_edit': {'type': 'boolean'},
                              'can_apply': {'type': 'boolean'},
                              'can_transfer_owner': {'type': 'boolean'}}},
 'DashboardWrite': {'type': 'object',
                    'additionalProperties': False,
                    'required': ['name', 'site', 'definition_json', 'reason'],
                    'properties': {'name': {'type': 'string', 'minLength': 1, 'maxLength': 80},
                                   'site': {'type': 'string', 'maxLength': 256},
                                   'definition_json': {'type': 'string',
                                                       'description': 'Strict JSON string containing '
                                                                      'DashboardDefinition version2. At '
                                                                      'most12 approved widgets, unique '
                                                                      'identifiers, supported sources '
                                                                      'and refresh/layout values. No '
                                                                      'arbitrary queries or stored '
                                                                      'observations.'},
                                   'reason': {'type': 'string', 'minLength': 1, 'maxLength': 2000}}}}

def add_dashboard_api(contract):
    from copy import deepcopy
    contract["paths"].update(deepcopy(DASHBOARD_PATHS))
    contract["components"]["schemas"].update(deepcopy(DASHBOARD_SCHEMAS))
