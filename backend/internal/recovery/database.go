package recovery

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/dbschema"
)

const NormalizeSQL = `SELECT set_config('TimeZone','UTC',true),set_config('DateStyle','ISO, YMD',true),set_config('extra_float_digits','3',true),set_config('bytea_output','hex',true),set_config('search_path','public,pg_catalog',true)`

// Owners and ACLs deliberately differ after --no-owner/--no-privileges restore.
// Runtime grants must be commissioned independently after provenance checking.
const SchemaSQL = `SELECT jsonb_build_object(
 'database',(SELECT jsonb_build_object('encoding',pg_encoding_to_char(d.encoding),'collation',d.datcollate,'ctype',d.datctype,'provider',d.datlocprovider,'locale',d.datlocale,'collation_version',d.datcollversion) FROM pg_database d WHERE d.datname=current_database()),
 'tables',(SELECT jsonb_agg(jsonb_build_object('name',c.relname,'rls',c.relrowsecurity,'forced_rls',c.relforcerowsecurity,'persistence',c.relpersistence,'options',c.reloptions,'replica_identity',c.relreplident,'access_method',(SELECT amname FROM pg_am WHERE oid=c.relam),
  'columns',(SELECT jsonb_agg(jsonb_build_object('name',a.attname,'type',format_type(a.atttypid,a.atttypmod),'not_null',a.attnotnull,'identity',a.attidentity,'generated',a.attgenerated,'default',pg_get_expr(d.adbin,d.adrelid),'collation',CASE WHEN a.attcollation=0 THEN NULL ELSE (SELECT n.nspname||'.'||co.collname FROM pg_collation co JOIN pg_namespace n ON n.oid=co.collnamespace WHERE co.oid=a.attcollation) END) ORDER BY a.attnum) FROM pg_attribute a LEFT JOIN pg_attrdef d ON d.adrelid=a.attrelid AND d.adnum=a.attnum WHERE a.attrelid=c.oid AND a.attnum>0 AND NOT a.attisdropped),
  'constraints',(SELECT jsonb_agg(jsonb_build_object('name',k.conname,'definition',pg_get_constraintdef(k.oid,true),'validated',k.convalidated) ORDER BY k.conname COLLATE "C") FROM pg_constraint k WHERE k.conrelid=c.oid),
  'indexes',(SELECT jsonb_agg(jsonb_build_object('definition',pg_get_indexdef(i.indexrelid),'valid',i.indisvalid,'ready',i.indisready,'live',i.indislive,'replica_identity',i.indisreplident,'clustered',i.indisclustered,'options',x.reloptions) ORDER BY x.relname COLLATE "C") FROM pg_index i JOIN pg_class x ON x.oid=i.indexrelid WHERE i.indrelid=c.oid),
  'policies',(SELECT jsonb_agg(jsonb_build_object('name',p.polname,'command',p.polcmd,'permissive',p.polpermissive,'roles',(SELECT jsonb_agg(CASE WHEN r.role_oid=0 THEN 'PUBLIC' ELSE pg_get_userbyid(r.role_oid)::text END ORDER BY CASE WHEN r.role_oid=0 THEN 'PUBLIC' ELSE pg_get_userbyid(r.role_oid)::text END COLLATE "C") FROM unnest(p.polroles) AS r(role_oid)),'qual',pg_get_expr(p.polqual,p.polrelid),'check',pg_get_expr(p.polwithcheck,p.polrelid)) ORDER BY p.polname COLLATE "C") FROM pg_policy p WHERE p.polrelid=c.oid),
  'triggers',(SELECT jsonb_agg(jsonb_build_object('definition',pg_get_triggerdef(t.oid,true),'enabled',t.tgenabled) ORDER BY t.tgname COLLATE "C") FROM pg_trigger t WHERE t.tgrelid=c.oid AND NOT t.tgisinternal)) ORDER BY c.relname COLLATE "C") FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind='r'),
 'views',(SELECT jsonb_agg(jsonb_build_object('name',c.relname,'definition',pg_get_viewdef(c.oid,true),'options',c.reloptions) ORDER BY c.relname COLLATE "C") FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind='v'),
 'functions',(SELECT jsonb_agg(pg_get_functiondef(p.oid) ORDER BY p.proname COLLATE "C",pg_get_function_identity_arguments(p.oid) COLLATE "C") FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='public' AND p.prokind IN ('f','p')),
 'types',(SELECT jsonb_agg(jsonb_build_object('name',t.typname,'kind',t.typtype,'base',format_type(t.typbasetype,t.typtypmod),'not_null',t.typnotnull,'default',t.typdefault,'collation',CASE WHEN t.typcollation=0 THEN NULL ELSE (SELECT n.nspname||'.'||co.collname FROM pg_collation co JOIN pg_namespace n ON n.oid=co.collnamespace WHERE co.oid=t.typcollation) END,
  'enum',(SELECT jsonb_agg(e.enumlabel ORDER BY e.enumsortorder) FROM pg_enum e WHERE e.enumtypid=t.oid),
  'constraints',(SELECT jsonb_agg(pg_get_constraintdef(k.oid,true) ORDER BY k.conname COLLATE "C") FROM pg_constraint k WHERE k.contypid=t.oid)) ORDER BY t.typname COLLATE "C") FROM pg_type t JOIN pg_namespace n ON n.oid=t.typnamespace WHERE n.nspname='public' AND t.typtype IN ('d','e'))
 )::text`

const UnsupportedSQL = `SELECT EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE (n.nspname='public' AND (c.relkind IN ('p','f','m','S','c') OR c.relispartition)) OR
 (n.nspname<>'public' AND n.nspname<>'information_schema' AND n.nspname !~ '^pg_' AND c.relkind IN ('r','p','f','m','S','v')))
 OR EXISTS(SELECT 1 FROM pg_namespace WHERE nspname<>'public' AND nspname<>'information_schema' AND nspname !~ '^pg_')
 OR EXISTS(SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='public' AND p.prokind NOT IN ('f','p'))
 OR EXISTS(SELECT 1 FROM pg_largeobject_metadata)
 OR EXISTS(SELECT 1 FROM pg_extension WHERE extname<>'plpgsql')
 OR EXISTS(SELECT 1 FROM pg_event_trigger)
 OR EXISTS(SELECT 1 FROM pg_inherits)
 OR EXISTS(SELECT 1 FROM pg_collation c JOIN pg_namespace n ON n.oid=c.collnamespace WHERE n.nspname='public')
 OR EXISTS(SELECT 1 FROM pg_operator o JOIN pg_namespace n ON n.oid=o.oprnamespace WHERE n.nspname='public')
 OR EXISTS(SELECT 1 FROM pg_type t JOIN pg_namespace n ON n.oid=t.typnamespace WHERE n.nspname='public' AND t.typtype NOT IN ('c','d','e') AND t.typelem=0)
 OR EXISTS(SELECT 1 FROM pg_rewrite r JOIN pg_class c ON c.oid=r.ev_class JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND r.rulename<>'_RETURN')
 OR EXISTS(SELECT 1 FROM pg_seclabel)
 OR EXISTS(SELECT 1 FROM pg_publication)
 OR EXISTS(SELECT 1 FROM pg_subscription)
 OR EXISTS(SELECT 1 FROM pg_foreign_data_wrapper)
 OR EXISTS(SELECT 1 FROM pg_foreign_server)
 OR EXISTS(SELECT 1 FROM pg_transform)
 OR EXISTS(SELECT 1 FROM pg_trigger t JOIN pg_class c ON c.oid=t.tgrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind='v')
 OR EXISTS(SELECT 1 FROM pg_opclass o JOIN pg_namespace n ON n.oid=o.opcnamespace WHERE n.nspname='public')
 OR EXISTS(SELECT 1 FROM pg_opfamily o JOIN pg_namespace n ON n.oid=o.opfnamespace WHERE n.nspname='public')
 OR EXISTS(SELECT 1 FROM pg_conversion o JOIN pg_namespace n ON n.oid=o.connamespace WHERE n.nspname='public')
 OR EXISTS(SELECT 1 FROM pg_ts_config o JOIN pg_namespace n ON n.oid=o.cfgnamespace WHERE n.nspname='public')
 OR EXISTS(SELECT 1 FROM pg_ts_dict o JOIN pg_namespace n ON n.oid=o.dictnamespace WHERE n.nspname='public')
 OR EXISTS(SELECT 1 FROM pg_ts_parser o JOIN pg_namespace n ON n.oid=o.prsnamespace WHERE n.nspname='public')
 OR EXISTS(SELECT 1 FROM pg_ts_template o JOIN pg_namespace n ON n.oid=o.tmplnamespace WHERE n.nspname='public')
 OR EXISTS(SELECT 1 FROM pg_cast WHERE oid>=16384)
 OR EXISTS(SELECT 1 FROM pg_language WHERE lanname NOT IN ('internal','c','sql','plpgsql'))`

type rowHasher struct {
	sum      hash.Hash
	rows     int64
	bytes    int64
	previous string
}

func newRowHasher(name string) *rowHasher {
	h := sha256.New()
	h.Write([]byte("noc/database-table/v1\n" + name + "\n"))
	return &rowHasher{sum: h}
}
func (h *rowHasher) add(row string) error {
	if len(row) > 16<<20 || row < h.previous || h.rows >= MaxRows || h.bytes+int64(len(row)) > MaxDataBytes {
		return fmt.Errorf("complete fingerprint row/order/size budget exceeded")
	}
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(row)))
	h.sum.Write(size[:])
	h.sum.Write([]byte(row))
	h.previous = row
	h.rows++
	h.bytes += int64(len(row))
	return nil
}

func FingerprintDatabase(ctx context.Context, tx pgx.Tx) (DatabaseProof, error) {
	var out DatabaseProof
	if _, err := tx.Exec(ctx, NormalizeSQL); err != nil {
		return out, err
	}
	var unsupported bool
	if err := tx.QueryRow(ctx, UnsupportedSQL).Scan(&unsupported); err != nil {
		return out, err
	}
	if unsupported {
		return out, fmt.Errorf("unsupported public data object or additional application schema; no partial fingerprint")
	}
	var schema string
	if err := tx.QueryRow(ctx, SchemaSQL).Scan(&schema); err != nil {
		return out, err
	}
	if len(schema) > 16<<20 {
		return out, fmt.Errorf("database schema fingerprint budget exceeded")
	}
	sh := sha256.Sum256([]byte("noc/database-schema/v1\n" + schema))
	out.SchemaSHA256 = hex.EncodeToString(sh[:])
	rows, err := tx.Query(ctx, `SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind='r' ORDER BY c.relname COLLATE "C" LIMIT 257`)
	if err != nil {
		return out, err
	}
	names := []string{}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			rows.Close()
			return out, err
		}
		names = append(names, name)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if len(names) < 1 || len(names) > MaxTables {
		return out, fmt.Errorf("complete database table budget exceeded")
	}
	var count, bytes int64
	for _, name := range names {
		if !tableName.MatchString(name) {
			return out, fmt.Errorf("unsupported application table name")
		}
		rows, err = tx.Query(ctx, `SELECT to_jsonb(t)::text FROM `+pgx.Identifier{"public", name}.Sanitize()+` AS t ORDER BY to_jsonb(t)::text COLLATE "C"`)
		if err != nil {
			return out, err
		}
		h := newRowHasher(name)
		for rows.Next() {
			var row string
			if err = rows.Scan(&row); err != nil {
				rows.Close()
				return out, err
			}
			if err = h.add(row); err != nil {
				rows.Close()
				return out, err
			}
			count++
			bytes += int64(len(row))
			if count > MaxRows || bytes > MaxDataBytes {
				rows.Close()
				return out, fmt.Errorf("complete database fingerprint aggregate budget exceeded")
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
		out.Tables = append(out.Tables, TableProof{Name: name, Rows: h.rows, SHA256: hex.EncodeToString(h.sum.Sum(nil))})
	}
	return out, out.Validate()
}

func BackupIdentity(ctx context.Context, tx pgx.Tx) error {
	var complete bool
	if err := tx.QueryRow(ctx, `SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname=current_user`).Scan(&complete); err != nil {
		return err
	}
	if !complete {
		return fmt.Errorf("trusted complete backup/restore identity with explicit BYPASSRLS required")
	}
	// All backup, census and restored-content reviews pass this boundary in
	// their own snapshot. A maximum/count pair alone cannot establish that each
	// required migration exists (a version zero can conceal a missing version).
	var versions []int
	if err := tx.QueryRow(ctx, dbschema.CurrentVersionsSQL).Scan(&versions); err != nil {
		return err
	}
	return dbschema.ValidateCurrentVersions(versions)
}

func Census(ctx context.Context, tx pgx.Tx) ([]WorkspaceProof, error) {
	rows, err := tx.Query(ctx, `SELECT id,name,state,version,archived_at,retention_until FROM workspaces ORDER BY id LIMIT 1001`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkspaceProof{}
	for rows.Next() {
		var w WorkspaceProof
		var archived, floor *time.Time
		if err = rows.Scan(&w.ID, &w.Name, &w.State, &w.Version, &archived, &floor); err != nil {
			return nil, err
		}
		if archived != nil {
			w.ArchivedAt = archived.UTC().Format(time.RFC3339Nano)
		}
		if floor != nil {
			w.RetentionUntil = floor.UTC().Format(time.RFC3339Nano)
		}
		out = append(out, w)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(out) < 1 || len(out) > MaxWorkspaces {
		return nil, fmt.Errorf("complete workspace census budget exceeded")
	}
	return out, nil
}
