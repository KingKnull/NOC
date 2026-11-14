package sentinel

import (
	"bytes"
	"context"
	"errors"

	"noc.local/platform/internal/sentinelrecords"
)

func (c *Client) SendRecord(ctx context.Context, pending *PendingRecord) (sentinelrecords.Receipt, error) {
	var receipt sentinelrecords.Receipt
	if c == nil || c.identity == nil || pending == nil || pending.Request.AgentID != c.identity.Enrollment.AgentID || !c.identity.AcceptsCapture(pending.Request.CertificateSHA256) || pending.SHA256 != sentinelrecords.Hash(pending.Canonical) {
		return receipt, errors.New("sentinel_pending_record_identity_invalid")
	}
	canonical, err := sentinelrecords.Canonical(pending.Request)
	if err != nil || !bytes.Equal(canonical, pending.Canonical) {
		return receipt, errors.New("sentinel_pending_record_payload_invalid")
	}
	if err = c.request(ctx, "POST", c.agentPath()+"/records", "", pending.Canonical, &receipt, 16<<10); err != nil {
		return receipt, err
	}
	if !sentinelrecords.Matches(receipt, pending.Request, pending.SHA256) {
		return receipt, errors.New("sentinel_record_receipt_unconfirmed")
	}
	return receipt, nil
}

// DeliverRecord reports true only after a matching server receipt and durable
// local ACK. Lost, malformed and ambiguous responses retain the same queue head.
func (c *Client) DeliverRecord(ctx context.Context, queue *RecordOutbox) (bool, error) {
	if queue == nil {
		return false, errors.New("sentinel_record_queue_required")
	}
	pending, err := queue.Peek()
	if err != nil || pending == nil {
		return false, err
	}
	receipt, err := c.SendRecord(ctx, pending)
	if err != nil {
		return false, err
	}
	if err = queue.Ack(receipt); err != nil {
		return false, err
	}
	return true, nil
}
