package logintel

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const MaxSavedExportBytes = 16 << 20
const maxProtectedExportBytes = 24 << 20
const exportFormat = "noc/log-export/v1"

type protectedExport struct {
	Format      string   `json:"format"`
	WorkspaceID string   `json:"workspace_id"`
	ID          string   `json:"id"`
	Sites       []string `json:"sites"`
	SHA256      string   `json:"sha256"`
	DataBase64  string   `json:"data_base64"`
}

func (j *Journal) exportPath(ws, id string) (string, error) {
	if !journalID.MatchString(ws) || !journalID.MatchString(id) {
		return "", ErrEventNotFound
	}
	return filepath.Join(j.opts.Directory, ".exports", ws, id+".export"), nil
}
func exportScope(scope Scope, artifact protectedExport) bool {
	if scope.WorkspaceID != artifact.WorkspaceID {
		return false
	}
	if len(scope.Sites) == 0 {
		return true
	}
	if len(artifact.Sites) == 0 {
		return false
	}
	for _, site := range artifact.Sites {
		found := false
		for _, allowed := range scope.Sites {
			if site == allowed {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}
func decodeProtectedExport(plain []byte, ws, id string) (protectedExport, error) {
	var artifact protectedExport
	if len(plain) > maxProtectedExportBytes {
		return artifact, ErrSearchBudget
	}
	if err := protectedJSON(plain, &artifact); err != nil {
		return artifact, err
	}
	if artifact.Format != exportFormat || artifact.WorkspaceID != ws || artifact.ID != id || len(artifact.Sites) > 256 || len(artifact.DataBase64) > MaxSavedExportBytes*4/3+8 {
		return artifact, fmt.Errorf("invalid protected export identity/scope")
	}
	for i, site := range artifact.Sites {
		if len(site) > 256 || i > 0 && site <= artifact.Sites[i-1] {
			return artifact, fmt.Errorf("invalid protected export site census")
		}
	}
	raw, err := base64.StdEncoding.DecodeString(artifact.DataBase64)
	if err != nil || len(raw) < 1 || len(raw) > MaxSavedExportBytes || evidenceHash(raw) != artifact.SHA256 {
		return artifact, fmt.Errorf("protected export content integrity failure")
	}
	return artifact, nil
}
func (j *Journal) readExportFile(ctx context.Context, ws, id string) (protectedExport, error) {
	path, err := j.exportPath(ws, id)
	if err != nil {
		return protectedExport{}, err
	}
	raw, err := privateReadContext(ctx, path, maxProtectedExportBytes)
	if err != nil {
		return protectedExport{}, err
	}
	plain, err := j.decryptProtected(raw, exportFormat+"/"+ws+"/"+id)
	if err != nil {
		return protectedExport{}, err
	}
	return decodeProtectedExport(plain, ws, id)
}

// SaveExport stores a bounded, already-authorized/redacted artifact. The caller
// must enforce current creator/job permissions before publication and download.
func (j *Journal) SaveExport(ctx context.Context, scope Scope, id string, data []byte) error {
	return j.withLock(ctx, func() error {
		path, err := j.exportPath(scope.WorkspaceID, id)
		if err != nil {
			return err
		}
		if len(data) < 1 || len(data) > MaxSavedExportBytes || len(scope.Sites) > 256 {
			return ErrSearchBudget
		}
		sites := append([]string{}, scope.Sites...)
		sort.Strings(sites)
		for i, site := range sites {
			if len(site) > 256 || i > 0 && site == sites[i-1] {
				return fmt.Errorf("invalid export scope")
			}
		}
		if err = j.recoverExportPending(ctx, scope.WorkspaceID, id); err != nil {
			return err
		}
		hash := evidenceHash(data)
		old, err := j.readExportFile(ctx, scope.WorkspaceID, id)
		if err == nil {
			if old.SHA256 != hash || strings.Join(old.Sites, "\x00") != strings.Join(sites, "\x00") {
				return ErrIdentityConflict
			}
			return nil
		}
		if !errors.Is(err, ErrEventNotFound) {
			return err
		}
		artifact := protectedExport{Format: exportFormat, WorkspaceID: scope.WorkspaceID, ID: id, Sites: sites, SHA256: hash, DataBase64: base64.StdEncoding.EncodeToString(data)}
		plain, err := json.Marshal(artifact)
		if err != nil {
			return err
		}
		raw, err := j.encryptProtected(plain, exportFormat+"/"+scope.WorkspaceID+"/"+id)
		if err != nil {
			return err
		}
		if err = j.reserveArtifactQuota(ctx, scope.WorkspaceID, int64(len(raw)), "export"); err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		return syncPublish(path, raw)
	})
}
func (j *Journal) ReadExport(ctx context.Context, scope Scope, id string) ([]byte, error) {
	artifact, err := j.readExportFile(ctx, scope.WorkspaceID, id)
	if err != nil {
		return nil, err
	}
	if !exportScope(scope, artifact) {
		return nil, ErrEventNotFound
	}
	return base64.StdEncoding.DecodeString(artifact.DataBase64)
}
func (j *Journal) recoverExportPending(ctx context.Context, ws, id string) error {
	path, err := j.exportPath(ws, id)
	if err != nil {
		return err
	}
	temporary := filepath.Join(filepath.Dir(path), ".publish-"+id)
	raw, err := privateReadContext(ctx, temporary, maxProtectedExportBytes)
	if errors.Is(err, ErrEventNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	plain, err := j.decryptProtected(raw, exportFormat+"/"+ws+"/"+id)
	if err != nil {
		return err
	}
	if _, err = decodeProtectedExport(plain, ws, id); err != nil {
		return err
	}
	existing, err := privateReadContext(ctx, path, maxProtectedExportBytes)
	if errors.Is(err, ErrEventNotFound) {
		if err = os.Link(temporary, path); err != nil {
			return err
		}
		if err = syncDirectory(filepath.Dir(path)); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if !bytes.Equal(existing, raw) {
		return ErrIdentityConflict
	}
	if err = os.Remove(temporary); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

// DeleteExport is an explicit artifact-expiry primitive, independent of evidence.
// Current job ownership/expiry/hold authority must be checked by the caller.
func (j *Journal) DeleteExport(ctx context.Context, scope Scope, id string) error {
	return j.withLock(ctx, func() error {
		artifact, err := j.readExportFile(ctx, scope.WorkspaceID, id)
		if errors.Is(err, ErrEventNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if !exportScope(scope, artifact) {
			return ErrEventNotFound
		}
		path, _ := j.exportPath(scope.WorkspaceID, id)
		raw, err := privateReadContext(ctx, path, maxProtectedExportBytes)
		if err != nil {
			return err
		}
		quota, err := j.readQuota(ctx)
		if err != nil {
			return err
		}
		usage := quota.Workspaces[scope.WorkspaceID]
		cost := int64(len(raw))
		if quota.Usage.Bytes < cost || quota.Usage.ExportBytes < cost || quota.Usage.ExportEvents < 1 || usage.Bytes < cost || usage.ExportBytes < cost || usage.ExportEvents < 1 {
			return fmt.Errorf("export quota/file divergence")
		}
		if err = os.Remove(path); err != nil {
			return err
		}
		if err = syncDirectory(filepath.Dir(path)); err != nil {
			return err
		}
		quota.Usage.Bytes -= cost
		quota.Usage.ExportBytes -= cost
		quota.Usage.ExportEvents--
		usage.Bytes -= cost
		usage.ExportBytes -= cost
		usage.ExportEvents--
		quota.Workspaces[scope.WorkspaceID] = usage
		return j.writeQuota(quota)
	})
}
