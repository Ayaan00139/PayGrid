package wallet

// this file has transaction function which ill be used to make transactions

import (
	"context"
	"fmt"

	"github.com/Ayaan00139/PayGrid/internal/platform/postgres"
	"github.com/Ayaan00139/PayGrid/internal/wallet/walletdb"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Posting is one line of a transaction: money in or out of the account
type Posting struct {
	AccountID uuid.UUID
	Direction Direction
	Amount    int64
	Currency  string
}

// NewTransaction is a transaction we want to record.
type NewTransaction struct {
	Description string
	Postings    []Posting // {AccountID: bobID,   Direction: Credit, Amount: 50000, Currency: "INR"},
}

// transaction is a posted journal entry, together with its entries
// is the the saved result returned from the DB
type Transaction struct {
	walletdb.Transaction
	Entries []Entry `json:"entries"`
}

// inTx runs a fn inside the database transaction, handling its queries bound to that transaction. It commit when fn returns null and rolls
// back otherwise. If the transaction collides with another one, all of it runs again, fn included with the help of retry function.
// A store from WithTx is alr inside its caller transaction: fn just joins it
func (s *Store) inTx(ctx context.Context, fn func(q *walletdb.Queries) error) error {
	if s.tx!=nil{
		return fn(s.q)
	}
	return postgres.Retry(ctx, func() error {
		return s.tryTx(ctx, fn)
	})
}

// tryTx makes one attempt at running fn inside a database transaction.
func (s *Store) tryTx(ctx context.Context, fn func(q *walletdb.Queries) error) error {
	// We dont use this...
	// tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	
	// Instead We Use This->

	// Our row lock rely on READ COMMITTED: every statement sees all the work committed before it started, even work we just waiting for. 
	// Ask for it, so a diff default on the server cant quietly break it

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("begin: %w", err) // early return so if there is any error defer will work and will roll back
	}
	// Rollback does nothing at call when transaction is commited and there is no error so we can safely do rollback in defer
	// And deffering it covers every early return, and even a panic, so its a win win
	defer tx.Rollback(ctx)

	if err := fn(s.q.WithTx(tx)); err != nil { //s.q.WithTx(tx) returns a new copy of *walletdb.Queries bound to your transaction tx instead of the connection pool.
		//means with this every query you call on it is forced to run inside
		return err
	}
	// Deffered Constraints, like our balance check, run here at commit.
	// the errors here sepecifies the errors we wrote in the ledger migrations
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// PostTransaction records a transaction and all of its entries atomically:
// either every entry is stored, or none are. Postgres rejects the whole thing
// at commit if its debits and credits don't balance.
func (s *Store) PostTransaction(ctx context.Context, nt NewTransaction) (Transaction, error) {
	var posted Transaction
	err := s.inTx(ctx, func(q *walletdb.Queries) error {
		var err error
		posted, err = insertTransaction(ctx, q, nt)
		return err
	})
	if err != nil {
		return Transaction{}, fmt.Errorf("PostTransaction: %w", err)
	}
	return posted, nil
}

// insertTransaction inserts a transaction and its entries with q, which must be bound to a database transaction: on its own, it isnt atomic.
func insertTransaction(ctx context.Context, q *walletdb.Queries, nt NewTransaction) (Transaction, error) {
	journal, err := q.CreateTransaction(ctx, nt.Description)
	if err != nil {
		return Transaction{}, fmt.Errorf("insert transaction: %w", err)
	}
	posted := Transaction{Transaction: journal} // now we can access the transaction id which we just created
	for _, p := range nt.Postings {             // nt postings has the info for the accounts and all which did the transaction passed by who ever calls the function
		entry, err := q.CreateEntry(ctx, walletdb.CreateEntryParams{
			TransactionID: journal.ID,
			AccountID:     p.AccountID,
			Direction:     p.Direction,
			Amount:        p.Amount,
			Currency:      p.Currency,
		})
		if err != nil {
			return Transaction{}, fmt.Errorf("insert entry: %w", err)
		}
		posted.Entries = append(posted.Entries, entry)
	}
	return posted, nil
}
