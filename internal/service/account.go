package service

import (
	"encoding/json"
	"errors"
	"fmt"

	"occstore/internal/storage"
)

// Account is the demo record payload. Amount is an integer number of minor
// units (e.g. cents) so all arithmetic is exact and there is no floating point
// nondeterminism in the committed state.
type Account struct {
	Amount int64 `json:"amount"`
}

// ErrInsufficientFunds is a business error: no state changes, but the outcome
// is still stored under the idempotency key so a retry cannot re-execute it.
var ErrInsufficientFunds = errors.New("insufficient funds")

// AccountService wraps the generic store with balance-specific semantics.
type AccountService struct {
	store *storage.Store
}

func NewAccountService(st *storage.Store) *AccountService {
	return &AccountService{store: st}
}

// Read returns the committed account and its optimistic version.
func (a *AccountService) Read(id string) (Account, uint64, bool) {
	view, ok := a.store.Get(id)
	if !ok {
		return Account{}, 0, false
	}
	var acc Account
	if err := json.Unmarshal(view.Data, &acc); err != nil {
		return Account{}, 0, false
	}
	return acc, view.Version, true
}

// Create inserts an account only if it does not already exist (ExpectedVersion
// = -1). It is itself an idempotent, optimistic submission.
func (a *AccountService) Create(idemKey, id string, amount int64) (storage.Outcome, error) {
	data, err := json.Marshal(Account{Amount: amount})
	if err != nil {
		return storage.Outcome{}, err
	}
	return a.store.Submit(storage.MutateRequest{
		IdempotencyKey:  idemKey,
		RecordKey:       id,
		ExpectedVersion: -1,
		Mutator: func(_ []byte) ([]byte, error) {
			return data, nil
		},
	})
}

// Deduct atomically decreases the balance by amount. The whole read-check-write
// runs inside the store's serialized commit, so a balance can never go negative
// and a retried idempotency key never deducts twice.
func (a *AccountService) Deduct(idemKey, id string, amount int64, expectedVersion int64) (storage.Outcome, error) {
	if amount <= 0 {
		return storage.Outcome{}, fmt.Errorf("deduction amount must be positive, got %d", amount)
	}
	return a.store.Submit(storage.MutateRequest{
		IdempotencyKey:  idemKey,
		RecordKey:       id,
		ExpectedVersion: expectedVersion,
		Mutator: func(current []byte) ([]byte, error) {
			var acc Account
			if len(current) > 0 {
				if err := json.Unmarshal(current, &acc); err != nil {
					return nil, err
				}
			}
			if acc.Amount < amount {
				return nil, ErrInsufficientFunds
			}
			acc.Amount -= amount
			return json.Marshal(acc)
		},
	})
}
