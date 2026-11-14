package sentinel

import (
	"context"
	"time"
)

const SampleFormat = "aether/sentinel-sample/v1"

// Measurement keeps exact source values at the JSON boundary. Counter deltas
// are observations, not claims that a restart, wrap or source gap was healthy.
type Measurement struct {
	Name                string            `json:"name"`
	Kind                string            `json:"kind"`
	Unit                string            `json:"unit"`
	Value               string            `json:"value"`
	Labels              map[string]string `json:"labels,omitempty"`
	Source              string            `json:"source"`
	CounterState        string            `json:"counter_state,omitempty"`
	Delta               string            `json:"delta,omitempty"`
	IntervalNanoseconds string            `json:"interval_nanoseconds,omitempty"`
}

type Capability struct {
	Source string `json:"source"`
	State  string `json:"state"`
	Code   string `json:"code,omitempty"`
}

type Collection struct {
	BootID       string        `json:"boot_id,omitempty"`
	ObservedAt   time.Time     `json:"observed_at"`
	Measurements []Measurement `json:"measurements"`
	Capabilities []Capability  `json:"capabilities"`
}

// Sample is a local observation until an enrolled sender adds identity verified
// by its certificate/control-plane contract. Local collection never fabricates
// tenant, site, asset, enrollment or certificate provenance.
type Sample struct {
	Format            string `json:"format"`
	Collector         string `json:"collector"`
	Sequence          string `json:"sequence"`
	IdentityState     string `json:"identity_state"`
	AgentID           string `json:"agent_id,omitempty"`
	ProducerID        string `json:"producer_id,omitempty"`
	CertificateSHA256 string `json:"certificate_sha256,omitempty"`
	ConfigRevision    string `json:"config_revision"`
	ConfigSHA256      string `json:"config_sha256"`
	Collection
}

type Collector interface {
	Name() string
	Collect(context.Context) (Collection, error)
	Close() error
}
