package platform

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

type neighborEmptyRows struct {
	pgx.Rows
	err error
}

func (r neighborEmptyRows) Close()     {}
func (r neighborEmptyRows) Next() bool { return false }
func (r neighborEmptyRows) Err() error { return r.err }

type neighborMembershipRow struct {
	member Object
	err    error
}

func (r neighborMembershipRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*(dest[0].(*[]byte)) = Marshal(r.member)
	return nil
}

type neighborFailureTx struct {
	pgx.Tx
	member Object
	failAt string
	err    error
}

func (t neighborFailureTx) Query(_ context.Context, query string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(query, "FROM "+t.failAt) {
		return neighborEmptyRows{err: t.err}, nil
	}
	return neighborEmptyRows{}, nil
}
func (t neighborFailureTx) QueryRow(context.Context, string, ...any) pgx.Row {
	if t.failAt == "authority" {
		return neighborMembershipRow{err: t.err}
	}
	return neighborMembershipRow{member: t.member}
}

func TestNeighborEvidenceReadFailuresDoNotBecomeEmptyTopology(t *testing.T) {
	for _, phase := range []string{"assets", "authority", "link_claims", "topology_neighbor_links"} {
		t.Run(phase, func(t *testing.T) {
			expected := errors.New("controlled neighbor evidence failure")
			p := Principal{ID: ID()}
			member := Object{"id": p.ID, "role": "admin", "state": "active", "sites": []string{}}
			tx := &Tx{WS: CoreWorkspace, sql: neighborFailureTx{member: member, failAt: phase, err: expected}}
			_, _, _, err := tx.discoverTopologyNeighbors(context.Background(), p, Membership{ID: CoreWorkspace}, ID())
			if !errors.Is(err, expected) {
				t.Fatalf("%s failure became empty/restricted topology: %v", phase, err)
			}
		})
	}
}

func TestNeighborAuthorityDenialRemainsExplicitlyRestricted(t *testing.T) {
	p := Principal{ID: ID()}
	tx := &Tx{WS: CoreWorkspace, sql: neighborFailureTx{failAt: "authority", err: ErrNotFound}}
	_, neighbors, restricted, err := tx.discoverTopologyNeighbors(context.Background(), p, Membership{ID: CoreWorkspace}, ID())
	if err != nil || !restricted || len(neighbors) != 0 {
		t.Fatal("legitimate authority denial lost its restricted-evidence state", restricted, err)
	}
}
