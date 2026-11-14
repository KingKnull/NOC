package sentinelcontrol

import (
	"bytes"
	"context"
	"errors"

	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelrecords"
)

func recordOriginalKey(workspace, agent, event string) (string, error) {
	if !sentinel.IsUUID(workspace) || !sentinel.IsUUID(agent) || !sentinel.IsUUID(event) {
		return "", errors.New("sentinel_record_journal_scope_invalid")
	}
	return sentinelrecords.Hash([]byte("noc/sentinel-record/v1\n" + workspace + "\n" + agent + "\n" + event)), nil
}

func validateRecordOriginal(agent, event string, raw []byte) error {
	var request sentinelrecords.Request
	if sentinel.DecodeStrictJSON(raw, &request, sentinel.MaxSampleBytes) != nil || request.AgentID != agent || request.EventID != event {
		return errors.New("sentinel_record_journal_original_invalid")
	}
	canonical, err := sentinelrecords.Canonical(request)
	if err != nil || !bytes.Equal(canonical, raw) {
		return errors.New("sentinel_record_journal_original_invalid")
	}
	return nil
}

// PutRecord shares the existing journal lock/capacity and encrypted file layout,
// with an independent record namespace. It never coerces records into samples.
func (j *Journal) PutRecord(ctx context.Context, workspace, agent, event string, raw []byte) (string, error) {
	key, err := recordOriginalKey(workspace, agent, event)
	if err != nil {
		return "", err
	}
	if err = validateRecordOriginal(agent, event, raw); err != nil {
		return "", err
	}
	return j.putOriginal(ctx, key, raw)
}

func (j *Journal) GetRecord(ctx context.Context, workspace, agent, event, hash string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key, err := recordOriginalKey(workspace, agent, event)
	if err != nil {
		return nil, err
	}
	raw, err := j.read(key)
	if err != nil {
		return nil, err
	}
	if sentinelrecords.Hash(raw) != hash {
		return nil, errors.New("sentinel_record_journal_payload_hash_mismatch")
	}
	if err = validateRecordOriginal(agent, event, raw); err != nil {
		return nil, err
	}
	return raw, nil
}
