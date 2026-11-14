// Package dbschema defines the supported database and retained-checkpoint
// compatibility contract. Artifact format versions are independent of it.
package dbschema

// Current is required for new backups, installation censuses, recovery review,
// recovery application and current collector execution authority.
const Current = 24

// CheckpointSupported names the additive retention proof schemas we can read.
// It does not authorize restoring a full backup of a different schema.
func CheckpointSupported(version int) bool {
	switch version {
	case 18, 19, 20, 21, 22, 23, Current:
		return true
	default:
		return false
	}
}

// CheckpointCompatible permits read-only planning across the declared additive
// migration path. Applying a plan still requires a Current-schema installation.
func CheckpointCompatible(source, target int) bool {
	return CheckpointSupported(source) && CheckpointSupported(target) && target >= source
}
