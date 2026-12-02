package sentinelcontrol

import (
	"sync"
	"time"
)

// CapacityObservation is this handle's last complete metadata observation or
// confirmed append. It is not live filesystem/crypto health, an accepted-receipt
// count or authority for admission/deletion. Other handles do not refresh it.
// Invalid observations retain the last good timestamp, but usage is unknown.
type CapacityObservation struct {
	EncryptedBytes int64
	Files          int
	PendingFiles   int
	MaxBytes       int64
	MaxFiles       int
	ObservedAt     time.Time
	Valid          bool
}

type journalObservation struct {
	mu    sync.Mutex
	value CapacityObservation
}

// CapacityObservation copies fixed-size memory only. It never scans files,
// obtains the journal kernel lock or refreshes the observation timestamp.
func (j *Journal) CapacityObservation() CapacityObservation {
	j.observation.mu.Lock()
	value := j.observation.value
	j.observation.mu.Unlock()
	value.MaxBytes, value.MaxFiles = j.maxBytes, j.maxRecords
	return value
}

func (j *Journal) observeCapacity(size int64, count, pending int, complete bool) {
	j.observation.mu.Lock()
	defer j.observation.mu.Unlock()
	if !complete {
		j.observation.value.Valid = false
		return
	}
	j.observation.value = CapacityObservation{EncryptedBytes: size, Files: count,
		PendingFiles: pending, ObservedAt: time.Now(), Valid: true}
}

func (j *Journal) observeCapacityAppend(needed int64) {
	j.observation.mu.Lock()
	defer j.observation.mu.Unlock()
	if j.observation.value.Valid {
		j.observation.value.EncryptedBytes += needed
		j.observation.value.Files++
		j.observation.value.ObservedAt = time.Now()
	}
}

func (j *Journal) invalidateCapacityObservation() {
	j.observation.mu.Lock()
	j.observation.value.Valid = false
	j.observation.mu.Unlock()
}
