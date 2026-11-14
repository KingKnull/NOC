# AETHER Query Language v1

AETHER queries are parsed into a bounded expression tree and translated into a backend filter. Operators cannot supply LogsQL pipes, backend tenant headers, URLs, subqueries, or scope overrides. Authorization is added independently of the expression.

## Examples

```text
Failed
"Failed SSH password"
host:server01 AND severity:critical
source:firewall OR application:sshd
event.category:authentication AND NOT user:root
(host:server01 OR host:server02) AND source_ip:192.168.1.10
source_ip:2001:db8::1
priority:>=32 AND priority:<40
timestamp:>=2026-11-14T12:00:00Z
structured_fields.path:"/root/.ssh/authorized_keys"
```

Empty text and standalone `*` match every event within the caller's authorized scope and time window. Unqualified text and quoted phrases perform literal substring matching on the masked message. Quotation preserves punctuation and spaces; it does not execute backend syntax. Use JSON-style double-quoted string escapes. A phrase can contain a literal pipe when quoted.

## Grammar and comparison

```text
expression = or-expression
or-expression = and-expression { "OR" and-expression }
and-expression = unary-expression { [ "AND" ] unary-expression }
unary-expression = "NOT" unary-expression | "(" expression ")" | predicate
predicate = text | quoted-text | "*" | field comparison value
comparison = ":" | "=" | "!=" | ">" | ">=" | "<" | "<="
```

`NOT` binds before `AND`, which binds before `OR`. Adjacent expressions imply `AND`. Logical keywords are uppercase; quote a keyword to search for its literal text.

Field `:` and `=` normally mean whole-field equality. For `message` and `raw_message`, `:` means substring matching and `=` means whole-field equality. Search storage intentionally has no unredacted `raw_message`; retrieve an original only through the separately authorized original-event API. Prefer `message` for indexed searches.

The case-sensitive request setting applies to text and field equality. Otherwise matching uses Unicode case folding. Numeric ordering is supported for `facility`, `priority`, and `severity_code`; values must be base-10 integers. Timestamp ordering is supported for `timestamp` and `received_timestamp`; values must include an RFC3339 timezone. Other field ordering is rejected rather than guessing numeric types.

## Fields

| Field | Aliases / meaning |
| --- | --- |
| `hostname` | `host`; reported host, distinct from authenticated source identity |
| `source_name` | `source`; configured source name |
| `source_id`, `source_type` | Application-owned source identity and type |
| `severity`, `severity_code`, `facility`, `priority` | Canonical severity and Syslog values |
| `application`, `service` | Reported application/service |
| `user_name` | `user` |
| `process_name`, `process_id` | `process` aliases process name |
| `event_category` | `event.category` |
| `event_action` | `event.action` |
| `event_outcome` | `event.outcome` |
| `event_code` | `event.code` |
| `source_ip`, `destination_ip` | `source.ip`, `destination.ip` |
| `transport_peer_ip` | Observed transport peer; not the claimed event source |
| `asset_id`, `site`, `event_id` | Scoped asset, site, and event references |
| `timestamp`, `received_timestamp` | Normalized event time and platform receipt time |
| `message` | Masked searchable message |
| `parser_name`, `parser_version`, `parse_status` | Parsing provenance |
| `structured_fields.<key>` | Scalar structured values; safe field names only |

Structured keys accept letters, digits, underscores, periods, and hyphens, starting with a letter. Nested scalar fields can be addressed with periods. Objects and arrays are not implicitly converted to searchable strings. Large integers remain exact JSON numbers during event decoding.

`workspace_id`, encrypted originals, internal envelope fields, and backend tenant fields are excluded from operator field filters. Selecting a site narrows results; it cannot broaden server-supplied authorization.

## Limits and errors

Queries are limited to 4,096 UTF-8 bytes, 256 tokens, 24 nested expressions, and 1,024 bytes per field value. Invalid UTF-8, unknown fields, unsupported comparisons, incomplete expressions, and unquoted backend syntax are rejected. Literal text is escaped before use in a Go-compatible regular expression; user queries cannot provide executable regular expressions. Detection-rule regex configuration is a separate reviewed surface.

The operator API accepts a positive time window of at most 31 days and pages of 1–200 events. Backend requests set a 10-second query timeout and disable partial cluster responses. Cancellation, invalid responses, oversized responses, or unavailable shards fail the query; no incomplete response is labeled an exact total.

Sorting and time windows are request parameters rather than query-language pipes. v1 does not implement joins, arbitrary aggregations, scripting, wildcard field discovery, or general-purpose backend query passthrough.
