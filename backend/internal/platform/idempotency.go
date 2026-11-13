package platform

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
)

// Mutation caching belongs to the same transaction as the domain write/audit.
// Credential plaintext is deliberately excluded from cached responses.
func (t *Tx) CachedMutation(ctx context.Context, actor, operation, key, hash string) (Object, bool, error) {
	if key == "" {
		return nil, false, nil
	}
	if t.sql != nil {
		var storedHash string
		var raw []byte
		err := t.sql.QueryRow(ctx, "SELECT payload_hash,response FROM mutations WHERE workspace_id=$1 AND actor=$2 AND operation=$3 AND mutation_key=$4", t.WS, actor, operation, key).Scan(&storedHash, &raw)
		if err == pgx.ErrNoRows {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		if storedHash != hash {
			return nil, false, ErrIdempotency
		}
		var result Object
		err = json.Unmarshal(raw, &result)
		return result, true, err
	}
	composite := t.WS + ":" + actor + ":" + operation + ":" + key
	entry := t.mem.Mutations[composite]
	if entry == nil {
		return nil, false, nil
	}
	if Str(entry, "hash") != hash {
		return nil, false, ErrIdempotency
	}
	result, _ := entry["response"].(map[string]any)
	return Clone(Object(result)), true, nil
}
func (t *Tx) CacheMutation(ctx context.Context, actor, operation, key, hash string, result Object) error {
	if key == "" {
		return nil
	}
	safe := Clone(result)
	delete(safe, "credential_token")
	if t.sql != nil {
		raw, _ := json.Marshal(safe)
		_, err := t.sql.Exec(ctx, "INSERT INTO mutations(workspace_id,actor,operation,mutation_key,payload_hash,response) VALUES($1,$2,$3,$4,$5,$6)", t.WS, actor, operation, key, hash, raw)
		return err
	}
	if t.mem.Mutations == nil {
		t.mem.Mutations = map[string]Object{}
	}
	t.mem.Mutations[t.WS+":"+actor+":"+operation+":"+key] = Object{"hash": hash, "response": safe}
	return nil
}
