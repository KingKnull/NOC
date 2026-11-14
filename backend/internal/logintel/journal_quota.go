package logintel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type quotaUsage struct {
	Bytes            int64 `json:"bytes"`
	Events           int   `json:"events"`
	EvidenceBytes    int64 `json:"evidence_bytes"`
	EvidenceEvents   int   `json:"evidence_events"`
	UnconfirmedFiles int   `json:"unconfirmed_files"`
	ExportBytes      int64 `json:"export_bytes"`
	ExportEvents     int   `json:"export_events"`
}
type journalQuota struct {
	Format     string                `json:"format"`
	Usage      quotaUsage            `json:"usage"`
	Workspaces map[string]quotaUsage `json:"workspaces"`
}

func addQuota(q *quotaUsage, cost int64, evidence, unconfirmed bool, export ...bool) {
	q.Bytes += cost
	if len(export) > 0 && export[0] {
		q.ExportBytes += cost
		q.ExportEvents++
	} else if evidence {
		q.EvidenceBytes += cost
		q.EvidenceEvents++
	} else {
		q.Events++
	}
	if unconfirmed {
		q.UnconfirmedFiles++
	}
}
func (j *Journal) readQuota(ctx context.Context) (journalQuota, error) {
	raw, err := privateReadContext(ctx, filepath.Join(j.opts.Directory, ".quota"), 2<<20)
	if err != nil {
		return journalQuota{}, err
	}
	plain, err := j.decryptProtected(raw, "noc/log-journal-quota/v1")
	if err != nil {
		return journalQuota{}, err
	}
	var q journalQuota
	if err = protectedJSON(plain, &q); err != nil {
		return q, err
	}
	if q.Format != "noc/log-journal-quota/v1" || q.Workspaces == nil || len(q.Workspaces) > 10000 || q.Usage.Bytes < 0 || q.Usage.Events < 0 {
		return q, fmt.Errorf("invalid protected quota state")
	}
	return q, nil
}
func (j *Journal) writeQuota(q journalQuota) error {
	plain, err := json.Marshal(q)
	if err != nil || len(plain) > 1<<20 {
		return ErrCapacity
	}
	raw, err := j.encryptProtected(plain, "noc/log-journal-quota/v1")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(j.opts.Directory, ".quota-publish-")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(temp, filepath.Join(j.opts.Directory, ".quota")); err != nil {
		return err
	}
	return syncDirectory(j.opts.Directory)
}
func (j *Journal) initializeQuota(ctx context.Context) error {
	if _, err := j.readQuota(ctx); err != nil && !errors.Is(err, ErrEventNotFound) {
		return err
	}
	return j.scanQuota(ctx)
}
func (j *Journal) scanQuota(ctx context.Context) error {
	q := journalQuota{Format: "noc/log-journal-quota/v1", Workspaces: map[string]quotaUsage{}}
	seen := map[string]bool{}
	files := 0
	err := filepath.WalkDir(j.opts.Directory, func(path string, d os.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in protected journal")
		}
		rel, _ := filepath.Rel(j.opts.Directory, path)
		parts := strings.Split(rel, string(filepath.Separator))
		if d.IsDir() {
			if path == j.opts.Directory {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if info.Mode().Perm()&0077 != 0 || len(parts) > 2 || parts[0] != ".evidence" && parts[0] != ".exports" && !journalID.MatchString(parts[0]) || len(parts) == 2 && ((parts[0] != ".evidence" && parts[0] != ".exports") || !journalID.MatchString(parts[1])) {
				return fmt.Errorf("invalid protected namespace")
			}
			return nil
		}
		files++
		if files > j.opts.MaxEvents+j.opts.MaxEvidenceEvents+j.opts.MaxExportEvents+10000 {
			return ErrCapacity
		}
		name := d.Name()
		if name == ".lock" || name == ".quota" {
			return nil
		}
		if strings.HasPrefix(name, ".quota-publish-") {
			if err := os.Remove(path); err != nil {
				return err
			}
			return syncDirectory(filepath.Dir(path))
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return fmt.Errorf("unsafe protected file")
		}
		evidence := len(parts) == 3 && parts[0] == ".evidence"
		export := len(parts) == 3 && parts[0] == ".exports"
		ws := ""
		if evidence || export {
			ws = parts[1]
		} else if len(parts) == 2 && journalID.MatchString(parts[0]) {
			ws = parts[0]
		}
		if ws == "" {
			return fmt.Errorf("unknown protected root file")
		}
		unconfirmed := strings.HasPrefix(name, ".publish-")
		id := strings.TrimSuffix(name, filepath.Ext(name))
		if unconfirmed {
			prefix := strings.TrimPrefix(name, ".publish-")
			if len(prefix) >= 36 && journalID.MatchString(prefix[:36]) && (len(prefix) == 36 || len(prefix) > 37 && prefix[36] == '-') {
				id = prefix[:36]
				extension := ".log"
				if evidence {
					extension = ".evidence"
				}
				if export {
					extension = ".export"
				}
				final := filepath.Join(filepath.Dir(path), id+extension)
				raw, err := privateReadContext(ctx, path, maxProtectedExportBytes)
				if err != nil {
					return err
				}
				existing, err := privateReadContext(ctx, final, maxProtectedExportBytes)
				if errors.Is(err, ErrEventNotFound) {
					if err = os.Link(path, final); err != nil {
						return err
					}
					if err = syncDirectory(filepath.Dir(final)); err != nil {
						return err
					}
				} else if err != nil {
					return err
				} else if !bytes.Equal(existing, raw) {
					return ErrIdentityConflict
				}
				if export {
					if _, err = j.readExportFile(ctx, ws, id); err != nil {
						return err
					}
				} else if evidence {
					if _, err = j.readEvidenceFile(ctx, ws, id); err != nil {
						return err
					}
				} else {
					if _, err = j.getContext(ctx, ws, id); err != nil {
						return err
					}
				}
				if err = os.Remove(path); err != nil {
					return err
				}
				if err = syncDirectory(filepath.Dir(path)); err != nil {
					return err
				}
				path = final
				unconfirmed = false
			}
		} else if !journalID.MatchString(id) || (!evidence && !export && filepath.Ext(name) != ".log") || (evidence && filepath.Ext(name) != ".evidence") || (export && filepath.Ext(name) != ".export") {
			return fmt.Errorf("invalid protected filename")
		}
		if !unconfirmed {
			if export {
				if _, err = j.readExportFile(ctx, ws, id); err != nil {
					return err
				}
			} else if evidence {
				if _, err = j.readEvidenceFile(ctx, ws, id); err != nil {
					return err
				}
			} else {
				if _, err = j.getContext(ctx, ws, id); err != nil {
					return err
				}
			}
		}
		if seen[path] {
			return nil
		}
		seen[path] = true
		addQuota(&q.Usage, info.Size(), evidence, unconfirmed, export)
		usage := q.Workspaces[ws]
		addQuota(&usage, info.Size(), evidence, unconfirmed, export)
		q.Workspaces[ws] = usage
		return nil
	})
	if err != nil {
		return err
	}
	return j.writeQuota(q)
}
func (j *Journal) Reconcile(ctx context.Context) error {
	return j.withLock(ctx, func() error {
		if _, err := j.readQuota(ctx); err != nil {
			return err
		}
		return j.scanQuota(ctx)
	})
}
func quotaPresentation(q quotaUsage, maxBytes int64, maxEvents int) JournalUsage {
	return JournalUsage{Bytes: q.Bytes, Events: q.Events, MaxBytes: maxBytes, MaxEvents: maxEvents, EvidenceBytes: q.EvidenceBytes, EvidenceEvents: q.EvidenceEvents, UnconfirmedFiles: q.UnconfirmedFiles, ExportBytes: q.ExportBytes, ExportEvents: q.ExportEvents}
}
func (j *Journal) WorkspaceUsage(ctx context.Context, ws string) (JournalUsage, error) {
	var out JournalUsage
	if !journalID.MatchString(ws) {
		return out, ErrEventNotFound
	}
	err := j.withLock(ctx, func() error {
		q, err := j.readQuota(ctx)
		out = quotaPresentation(q.Workspaces[ws], j.opts.MaxWorkspaceBytes, j.opts.MaxWorkspaceEvents)
		return err
	})
	return out, err
}
func (j *Journal) reserveQuota(ctx context.Context, ws string, cost int64, evidence bool) error {
	kind := "log"
	if evidence {
		kind = "evidence"
	}
	return j.reserveArtifactQuota(ctx, ws, cost, kind)
}
func (j *Journal) reserveArtifactQuota(ctx context.Context, ws string, cost int64, kind string) error {
	q, err := j.readQuota(ctx)
	if err != nil {
		return err
	}
	scope := q.Workspaces[ws]
	if kind != "log" && kind != "evidence" && kind != "export" {
		return fmt.Errorf("unknown journal reservation kind")
	}
	if cost < 1 || q.Usage.Bytes > j.opts.MaxBytes-cost || scope.Bytes > j.opts.MaxWorkspaceBytes-cost || kind == "log" && (q.Usage.Events >= j.opts.MaxEvents || scope.Events >= j.opts.MaxWorkspaceEvents) || kind == "evidence" && (q.Usage.EvidenceEvents >= j.opts.MaxEvidenceEvents || q.Usage.EvidenceBytes > j.opts.MaxEvidenceBytes-cost) || kind == "export" && (q.Usage.ExportEvents >= j.opts.MaxExportEvents || q.Usage.ExportBytes > j.opts.MaxExportBytes-cost) {
		return ErrCapacity
	}
	if _, ok := q.Workspaces[ws]; !ok && len(q.Workspaces) >= 10000 {
		return ErrCapacity
	}
	var fs syscall.Statfs_t
	if err = syscall.Statfs(j.opts.Directory, &fs); err != nil {
		return err
	}
	if fs.Bsize <= 0 || fs.Bavail > ^uint64(0)/uint64(fs.Bsize) {
		return ErrCapacity
	}
	available := fs.Bavail * uint64(fs.Bsize)
	required := uint64(cost) + 3*uint64(fs.Bsize)
	if available < j.opts.ReserveBytes || available-j.opts.ReserveBytes < required {
		return ErrCapacity
	}
	addQuota(&q.Usage, cost, kind == "evidence", false, kind == "export")
	addQuota(&scope, cost, kind == "evidence", false, kind == "export")
	q.Workspaces[ws] = scope
	return j.writeQuota(q)
}
