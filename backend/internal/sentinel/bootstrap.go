package sentinel

import (
	"encoding/json"
	"time"

	"noc.local/platform/internal/spoolpublish"
	"noc.local/platform/internal/spoolslot"
)

func metricBootstrapBinding(agent string) string {
	return "aether/sentinel/metric-bootstrap/v1\x00" + agent
}
func metricBootstrapValidator(agent string, history []string) spoolpublish.BootstrapValidator {
	return func(files []spoolpublish.BootstrapFile) ([]byte, error) {
		var state queueState
		if len(files) != 1 || files[0].Name != "state.json" || DecodeStrictJSON(files[0].Data, &state, queueMetadataReserve) != nil || !validMetricQueueState(state, agent, history) || state.NextSequence != 1 {
			return nil, ErrQueueIntegrity
		}
		return state.Key, nil
	}
}
func recordBootstrapBinding(agent, producer string) string {
	return "aether/sentinel/record-bootstrap/v1\x00" + agent + "\x00" + producer
}
func recordBootstrapValidator(agent, producer string, history []string) spoolpublish.BootstrapValidator {
	return func(files []spoolpublish.BootstrapFile) ([]byte, error) {
		var state recordQueueState
		var marker recordQueueMarker
		if len(files) != 2 || files[0].Name != "state.json" || files[1].Name != "initialized.json" || DecodeStrictJSON(files[0].Data, &state, queueMetadataReserve) != nil || !validRecordQueueState(state, agent, producer, history) || state.NextSequence != 1 || state.LastAcknowledged != 0 || state.LastReceipt != nil || DecodeStrictJSON(files[1].Data, &marker, 1024) != nil || marker != (&RecordOutbox{state: state}).marker() {
			return nil, ErrQueueIntegrity
		}
		return state.Key, nil
	}
}
func (q *Outbox) beginBootstrap(agent string, history []string) error {
	raw, err := json.Marshal(q.state)
	if err != nil {
		return err
	}
	locked, err := initialCapacitySlots(q.state.Key, agent, q.state.ProducerID, "")
	if err != nil {
		return err
	}
	return spoolpublish.BeginLockedBootstrap(q.directory, q.lock, "instance.lock", metricBootstrapBinding(agent), []spoolpublish.BootstrapFile{{Name: "state.json", Data: raw}}, locked, metricLockedBootstrapValidator(agent, history))
}
func (q *RecordOutbox) beginBootstrap(agent, producer string, history []string) error {
	raw, err := json.Marshal(q.state)
	if err != nil {
		return err
	}
	marker, err := json.Marshal(q.marker())
	if err != nil {
		return err
	}
	locked, err := initialCapacitySlots(q.state.Key, agent, producer, typedCapacityScope)
	if err != nil {
		return err
	}
	return spoolpublish.BeginLockedBootstrap(q.directory, q.lock, "instance.lock", recordBootstrapBinding(agent, producer), []spoolpublish.BootstrapFile{{Name: "state.json", Data: raw}, {Name: "initialized.json", Data: marker}}, locked, recordLockedBootstrapValidator(agent, producer, history))
}

func capacityBinding(agent, producer, scope string) (string, error) {
	domain := "aether/sentinel/capacity/v1\x00"
	if scope == typedCapacityScope {
		domain = "aether/sentinel/typed-capacity/v1\x00"
	} else if scope != "" {
		return "", ErrQueueIntegrity
	}
	return domain + agent + "\x00" + producer, nil
}
func initialCapacitySlots(key []byte, agent, producer, scope string) ([]byte, error) {
	binding, err := capacityBinding(agent, producer, scope)
	if err != nil {
		return nil, err
	}
	l := &capacityLedger{key: key, binding: binding, scope: scope}
	state := capacityState{Scope: scope, Since: time.Now().UTC()}
	a, err := l.slot(state, 2)
	if err != nil {
		return nil, err
	}
	b, err := l.slot(state, 1)
	if err != nil {
		return nil, err
	}
	return append(a, b...), nil
}
func validateInitialCapacitySlots(raw, key []byte, agent, producer, scope string) error {
	binding, err := capacityBinding(agent, producer, scope)
	if err != nil || len(raw) != spoolslot.FileBytes {
		return ErrQueueIntegrity
	}
	l := &capacityLedger{key: key, binding: binding, scope: scope}
	a, ar, av := l.readSlot(raw[:spoolslot.Bytes])
	b, br, bv := l.readSlot(raw[spoolslot.Bytes:])
	initial := capacityState{Scope: scope, Since: a.Since}
	if !av || !bv || ar != 2 || br != 1 || a != initial || b != initial {
		return ErrQueueIntegrity
	}
	return nil
}
func metricLockedBootstrapValidator(agent string, history []string) spoolpublish.LockedBootstrapValidator {
	return func(files []spoolpublish.BootstrapFile, raw []byte) ([]byte, error) {
		key, err := metricBootstrapValidator(agent, history)(files)
		if err != nil {
			return nil, err
		}
		var state queueState
		if DecodeStrictJSON(files[0].Data, &state, queueMetadataReserve) != nil {
			return nil, ErrQueueIntegrity
		}
		if err = validateInitialCapacitySlots(raw, key, agent, state.ProducerID, ""); err != nil {
			return nil, err
		}
		return key, nil
	}
}
func recordLockedBootstrapValidator(agent, producer string, history []string) spoolpublish.LockedBootstrapValidator {
	return func(files []spoolpublish.BootstrapFile, raw []byte) ([]byte, error) {
		key, err := recordBootstrapValidator(agent, producer, history)(files)
		if err != nil {
			return nil, err
		}
		if err = validateInitialCapacitySlots(raw, key, agent, producer, typedCapacityScope); err != nil {
			return nil, err
		}
		return key, nil
	}
}
