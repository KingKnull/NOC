package platform

import (
	"context"
	"github.com/jackc/pgx/v5"
	"strings"
	"sync"
)

type pagingTraceKey struct{}
type pagingCapacityTrace struct {
	mu                         sync.Mutex
	queries, returned, maxRows int64
	dispatchSQL                string
	rootSQL, mutableSQL        string
}

func (c *pagingCapacityTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(data.SQL, "SELECT n.data,public.paging_clock_ns") {
		c.mu.Lock()
		c.dispatchSQL = data.SQL
		c.mu.Unlock()
	}
	if strings.HasPrefix(data.SQL, "SELECT r.id::text,r.data FROM notifications r") {
		c.mu.Lock()
		if strings.Contains(data.SQL, "r.stage=0") {
			c.rootSQL = data.SQL
		}
		if strings.Contains(data.SQL, "'suppressed'") {
			c.mutableSQL = data.SQL
		}
		c.mu.Unlock()
	}
	return context.WithValue(ctx, pagingTraceKey{}, data.SQL)
}
func (c *pagingCapacityTrace) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	query, _ := ctx.Value(pagingTraceKey{}).(string)
	if !strings.Contains(strings.ToLower(query), "from notifications") || !strings.HasPrefix(data.CommandTag.String(), "SELECT") {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	n := data.CommandTag.RowsAffected()
	c.queries++
	c.returned += n
	if n > c.maxRows {
		c.maxRows = n
	}
}
func (c *pagingCapacityTrace) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.queries, c.returned, c.maxRows = 0, 0, 0
}
func (c *pagingCapacityTrace) values() (int64, int64, int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.queries, c.returned, c.maxRows
}
