export const connector = { id: "collector", site: "Local lab", collector_config: { template: "flow_ipfix", asset_id: "asset", definition_hash: "hash" } };
export const fixture = () => ({
  workspace_id: "core", connector_id: "collector", asset_id: "asset", site: "Local lab", definition_hash: "hash",
  as_of: "2026-11-14T12:00:00Z", from: "2026-11-14T11:00:00Z", to: "2026-11-14T12:00:00Z", group: "source",
  filters: { src: "", dst: "", dst_port: "", protocol: "", interface: "" }, bytes: "9007199254740993", packets: "2",
  records: 1, groups_total: 1, more_available: false, retained_records: 1, record_limit: 5000, visibility: "current_records", sampling_status: "unknown",
  measurement_note: "Reported deltas, no scaling. UDP loss and header export sequence unverified.",
  top_talkers: [{ key: "10.0.0.5", bytes: "9007199254740993", packets: "2", records: 1 }],
  items: [{ workspace_id: "core", connector_id: "collector", asset_id: "asset", site: "Local lab", definition_hash: "hash",
    record_key: "key", src: "10.0.0.5", dst: "2001:db8::10", src_port: "50100", dst_port: "443", protocol: "tcp",
    exporter_ip: "127.0.0.1", receipt_id: "original-receipt", sample_sha256: "original-fingerprint", normalization_version: 1,
    in_bytes: "9007199254740993", in_packets: "2", flow_start_ms: "1794657590000", flow_end_ms: "1794657600000",
    observation_domain_id: "42", template_id: "256", in_snmp: "1", out_snmp: "2", flow_id: "1",
    observed_at: "2026-11-14T12:00:00Z", received_at: "2026-11-14T12:00:01Z" }]
});
