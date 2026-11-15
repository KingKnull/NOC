package sentinel

import "errors"

// Package compatibility is explicit; a new on-disk contract requires a reviewed
// migration/recovery decision before this identifier changes.
const LocalStateContract = "aether/sentinel-local-state/approved-v1-bootstrap-v2"

type InstallationLock struct {
	Directory string `json:"directory"`
	Name      string `json:"name"`
}

type InstallationView struct {
	Format        string             `json:"format"`
	StateContract string             `json:"state_contract"`
	Locks         []InstallationLock `json:"locks"`
}

// Inspection validates local policy only. It never creates a directory/lock,
// reads a credential or original, opens queue state, or contacts the platform.
func InspectInstallationConfig(cfg Config) (InstallationView, error) {
	v := InstallationView{Format: "aether/sentinel-installation/v1", StateContract: LocalStateContract}
	if err := cfg.Validate(); err != nil {
		return v, err
	}
	if cfg.ControlPlane == nil || cfg.Queue == nil {
		return v, errors.New("sentinel_installation_requires_enrolled_configuration")
	}
	v.Locks = []InstallationLock{{cfg.ControlPlane.IdentityDirectory, "instance.lock"}, {cfg.Queue.Directory, "instance.lock"}}
	if cfg.LogQueue != nil {
		v.Locks = append(v.Locks, InstallationLock{cfg.LogQueue.Directory, ".collector.lock"})
	}
	if cfg.RecordsQueue != nil {
		v.Locks = append(v.Locks, InstallationLock{cfg.RecordsQueue.Directory, "instance.lock"})
	}
	for i, lock := range v.Locks {
		for _, previous := range v.Locks[:i] {
			if pathsOverlap(previous.Directory, lock.Directory) {
				return v, errors.New("sentinel_installation_state_directories_overlap")
			}
		}
	}
	return v, nil
}
