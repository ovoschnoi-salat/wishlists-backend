package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func (q *Queries) InTransaction(ctx context.Context, run func(*Queries) error) error {
	return q.inTransaction(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, run)
}

// InReadTransaction shares a snapshot across access checks and the reads they authorize.
func (q *Queries) InReadTransaction(ctx context.Context, run func(*Queries) error) error {
	return q.inTransaction(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, run)
}

func (q *Queries) inTransaction(ctx context.Context, options pgx.TxOptions, run func(*Queries) error) error {
	db, ok := q.db.(interface {
		BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
	})
	if !ok {
		return fmt.Errorf("store requires transaction support")
	}
	return pgx.BeginTxFunc(ctx, db, options, func(tx pgx.Tx) error {
		return run(q.WithTx(tx))
	})
}
