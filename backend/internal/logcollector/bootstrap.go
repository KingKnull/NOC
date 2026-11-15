package logcollector

import (
	"encoding/json"
	"reflect"
	"time"

	"noc.local/platform/internal/spoolpublish"
	"noc.local/platform/internal/spoolslot"
)

func (s *Store) bootstrapBinding() string {
	agent := ""
	if s.opts.Sentinel != nil {
		agent = s.opts.Sentinel.AgentID
	}
	return "aether/logcollector/bootstrap/v1\x00" + s.opts.SourceID + "\x00" + agent
}
func (s *Store) bootstrapValidator(files []spoolpublish.BootstrapFile) ([]byte, error) {
	var state diskState
	if len(files) != 2 || files[0].Name != "buffer.key" || len(files[0].Data) != 32 || files[1].Name != "state.json" || StrictJSON(files[1].Data, &state) != nil || !s.validState(state) || len(state.Positions) != 0 || len(state.Active) != 0 {
		return nil, ErrIntegrity
	}
	return files[0].Data, nil
}
func (s *Store) beginBootstrap() error {
	raw, err := json.Marshal(s.state)
	if err != nil {
		return err
	}
	locked, err := s.initialAccountingSlots()
	if err != nil {
		return err
	}
	return spoolpublish.BeginLockedBootstrap(s.directory, s.lock, ".collector.lock", s.bootstrapBinding(), []spoolpublish.BootstrapFile{{Name: "buffer.key", Data: s.key}, {Name: "state.json", Data: raw}}, locked, s.lockedBootstrapValidator)
}
func logAccountingBinding(source, namespace, agent string) string {
	return "aether/sentinel/log-accounting/v1\x00" + source + "\x00" + namespace + "\x00" + agent
}
func initialLogAccountingState() accountingState {
	return accountingState{Report: Accounting{Format: 1, Scope: "log_inputs", Since: time.Now().UTC(), AdmissionBlocksLowerBound: "0", AdmissionBytesLowerBound: "0", SourceGapObservationsLowerBound: "0", OversizedObservationsLowerBound: "0", UncleanRestarts: "0"}}
}
func (s *Store) initialAccountingSlots() ([]byte, error) {
	l := &accountingLedger{key: s.key, binding: logAccountingBinding(s.state.SourceID, s.state.Namespace, s.state.SentinelAgentID)}
	state := initialLogAccountingState()
	a, err := l.encode(state, 2)
	if err != nil {
		return nil, err
	}
	b, err := l.encode(state, 1)
	if err != nil {
		return nil, err
	}
	return append(a, b...), nil
}
func (s *Store) lockedBootstrapValidator(files []spoolpublish.BootstrapFile, raw []byte) ([]byte, error) {
	key, err := s.bootstrapValidator(files)
	if err != nil || len(raw) != spoolslot.FileBytes {
		return nil, ErrIntegrity
	}
	var state diskState
	if StrictJSON(files[1].Data, &state) != nil {
		return nil, ErrIntegrity
	}
	l := &accountingLedger{key: key, binding: logAccountingBinding(state.SourceID, state.Namespace, state.SentinelAgentID)}
	a, ar, av := l.decode(raw[:spoolslot.Bytes])
	b, br, bv := l.decode(raw[spoolslot.Bytes:])
	initial := initialLogAccountingState()
	initial.Report.Since = a.Report.Since
	if !av || !bv || ar != 2 || br != 1 || !reflect.DeepEqual(a, initial) || !reflect.DeepEqual(b, initial) {
		return nil, ErrIntegrity
	}
	return key, nil
}
