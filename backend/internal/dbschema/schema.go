// Package dbschema defines the supported database and retained-checkpoint
// compatibility contract. Artifact format versions are independent of it.
package dbschema

import "fmt"

// Current is required for new backups, installation censuses, recovery review,
// recovery application and current collector execution authority.
const Current = 48

// CurrentVersionsSQL binds readiness and recovery admission to every applied
// version, rather than max/count values that can conceal a missing migration.
const CurrentVersionsSQL = `SELECT coalesce(array_agg(version ORDER BY version),'{}'::integer[]) FROM public.schema_migrations`

// ValidateCurrentVersions requires an ordered, complete migration set. Callers
// read it in their own transaction snapshot; artifact format versions remain
// independent of the database migration ledger.
func ValidateCurrentVersions(versions []int) error {
	if len(versions) != Current {
		return fmt.Errorf("schema %03d requires every migration from 1 through %d", Current, Current)
	}
	for index, version := range versions {
		if version != index+1 {
			return fmt.Errorf("schema %03d migration set is incomplete or unsupported", Current)
		}
	}
	return nil
}

// CheckpointSupported names the additive retention proof schemas we can read.
// It does not authorize restoring a full backup of a different schema.
func CheckpointSupported(version int) bool {
	switch version {
	case 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, Current:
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
