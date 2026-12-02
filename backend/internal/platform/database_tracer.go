package platform

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type databaseTraceKey struct{ operation int }
type databaseTracer struct{ metrics *databaseMetrics }

func (t *databaseTracer) start(ctx context.Context, operation int) context.Context {
	t.metrics.operationStart(operation)
	return context.WithValue(ctx, databaseTraceKey{operation}, time.Now())
}
func (t *databaseTracer) end(ctx context.Context, operation int, err error) {
	if at, ok := ctx.Value(databaseTraceKey{operation}).(time.Time); ok {
		t.metrics.operationEnd(operation, time.Since(at), err)
	}
}
func (t *databaseTracer) TraceAcquireStart(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireStartData) context.Context {
	return t.start(ctx, dbAcquire)
}
func (t *databaseTracer) TraceAcquireEnd(ctx context.Context, _ *pgxpool.Pool, data pgxpool.TraceAcquireEndData) {
	t.end(ctx, dbAcquire, data.Err)
}
func (t *databaseTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return t.start(ctx, dbQuery)
}
func (t *databaseTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	t.end(ctx, dbQuery, data.Err)
}
func (t *databaseTracer) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	return t.start(ctx, dbBatch)
}
func (*databaseTracer) TraceBatchQuery(context.Context, *pgx.Conn, pgx.TraceBatchQueryData) {}
func (t *databaseTracer) TraceBatchEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceBatchEndData) {
	t.end(ctx, dbBatch, data.Err)
}
func (t *databaseTracer) TraceCopyFromStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceCopyFromStartData) context.Context {
	return t.start(ctx, dbCopy)
}
func (t *databaseTracer) TraceCopyFromEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceCopyFromEndData) {
	t.end(ctx, dbCopy, data.Err)
}
func (t *databaseTracer) TraceConnectStart(ctx context.Context, _ pgx.TraceConnectStartData) context.Context {
	return t.start(ctx, dbConnect)
}
func (t *databaseTracer) TraceConnectEnd(ctx context.Context, data pgx.TraceConnectEndData) {
	t.end(ctx, dbConnect, data.Err)
}
func (t *databaseTracer) TracePrepareStart(ctx context.Context, _ *pgx.Conn, _ pgx.TracePrepareStartData) context.Context {
	return t.start(ctx, dbPrepare)
}
func (t *databaseTracer) TracePrepareEnd(ctx context.Context, _ *pgx.Conn, data pgx.TracePrepareEndData) {
	t.end(ctx, dbPrepare, data.Err)
}

var _ pgx.QueryTracer = (*databaseTracer)(nil)
var _ pgx.BatchTracer = (*databaseTracer)(nil)
var _ pgx.CopyFromTracer = (*databaseTracer)(nil)
var _ pgx.ConnectTracer = (*databaseTracer)(nil)
var _ pgx.PrepareTracer = (*databaseTracer)(nil)
var _ pgxpool.AcquireTracer = (*databaseTracer)(nil)
