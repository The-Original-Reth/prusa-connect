// Package admissiontest is the cases every admission.Store has to pass.
//
// A driver's own tests run on a store kept in a map, and the host keeps the
// same rows in a database with an index on them. The two have to accept and
// refuse the same rows. A driver test otherwise passes on a write the
// database refuses. Both run Contract.
package admissiontest

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prusa3d/prusa-connect/internal/kernel/admission"
)

const connector = "xbuddy"

// usable is how long a waiting row of these cases stays usable.
const usable = 24 * time.Hour

// rows counts the rows these cases have made. A row takes the count as its
// place in the order the machines registered in, so a store loads the rows of
// one case in the order the case made them.
var rows atomic.Uint64

// row is one registration of the connector the cases write under.
func row(code, fingerprint string, approved bool) admission.Record {
	issued := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)

	record := admission.Record{
		Connector: connector, Code: code, Fingerprint: fingerprint, TokenHash: "hash-" + code,
		Kind: "printer", Approved: approved, Endorsed: approved, Completed: approved,
		IssuedAt: issued, Seq: rows.Add(1),
	}

	if !approved {
		record.ExpiresAt = issued.Add(usable)
	}

	return record
}

// codes is the codes a store holds for the connector, in the order it loads
// them.
func codes(ctx context.Context, t *testing.T, store admission.Store) []string {
	t.Helper()

	held, err := store.Load(ctx, connector)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	out := make([]string, 0, len(held))
	for _, one := range held {
		out = append(out, one.Code)
	}

	return out
}

func save(ctx context.Context, t *testing.T, store admission.Store, records ...admission.Record) {
	t.Helper()

	for _, record := range records {
		if err := store.Save(ctx, record); err != nil {
			t.Fatalf("save %s: %v", record.Code, err)
		}
	}
}

// Contract runs the cases against the stores open returns. Each case takes a
// store of its own, with nothing in it.
func Contract(t *testing.T, open func(t *testing.T) admission.Store) {
	t.Helper()

	// A printer that holds a token registers again, and the new request waits
	// for an operator beside the registration the printer keeps.
	t.Run("a waiting row is stored beside the approved row of its fingerprint", func(t *testing.T) {
		store, ctx := open(t), t.Context()

		save(ctx, t, store, row("HELD", "FP-1", true), row("WAITING", "FP-1", false))

		if got := codes(ctx, t, store); !slices.Equal(got, []string{"HELD", "WAITING"}) {
			t.Fatalf("the store holds %v, want the approved row and the waiting one", got)
		}
	})

	// A code nobody approved runs out, and the printer registers again under a
	// new one while the old row is still stored.
	t.Run("two waiting rows of one fingerprint are both stored", func(t *testing.T) {
		store, ctx := open(t), t.Context()

		save(ctx, t, store, row("FIRST", "FP-1", false), row("SECOND", "FP-1", false))

		if got := codes(ctx, t, store); !slices.Equal(got, []string{"FIRST", "SECOND"}) {
			t.Fatalf("the store holds %v, want both waiting rows", got)
		}
	})

	// An approved row is a token that connects. Two of them for one printer
	// would be two tokens, and one of them is the token an operator replaced.
	t.Run("a second approved row for one fingerprint is refused", func(t *testing.T) {
		store, ctx := open(t), t.Context()

		save(ctx, t, store, row("HELD", "FP-1", true))

		if err := store.Save(ctx, row("OTHER", "FP-1", true)); err == nil {
			t.Fatal("a second approved row for the fingerprint was stored")
		}

		if got := codes(ctx, t, store); !slices.Equal(got, []string{"HELD"}) {
			t.Fatalf("the store holds %v, want only the first approved row", got)
		}
	})

	t.Run("a replace stores the new row and removes the old one", func(t *testing.T) {
		store, ctx := open(t), t.Context()

		save(ctx, t, store, row("HELD", "FP-1", true), row("WAITING", "FP-1", false))

		if err := store.Replace(ctx, "HELD", row("WAITING", "FP-1", true)); err != nil {
			t.Fatalf("replace: %v", err)
		}

		held, err := store.Load(ctx, connector)
		if err != nil {
			t.Fatalf("load: %v", err)
		}

		if len(held) != 1 || held[0].Code != "WAITING" || !held[0].Approved {
			t.Fatalf("the store holds %+v, want the one approved row that replaced the other", held)
		}
	})

	// The removal and the write are one change. A store that made the removal
	// and then refused the write would leave the printer with no registration.
	t.Run("a replace that is refused removes nothing", func(t *testing.T) {
		store, ctx := open(t), t.Context()

		save(ctx, t, store,
			row("HELD", "FP-1", true), row("NEIGHBOUR", "FP-2", true), row("WAITING", "FP-1", false))

		// HELD still holds FP-1, so approving WAITING in place of NEIGHBOUR is a
		// second approved row for FP-1.
		if err := store.Replace(ctx, "NEIGHBOUR", row("WAITING", "FP-1", true)); err == nil {
			t.Fatal("a replace that leaves two approved rows for one fingerprint was accepted")
		}

		if got := codes(ctx, t, store); !slices.Equal(got, []string{"HELD", "NEIGHBOUR", "WAITING"}) {
			t.Fatalf("the store holds %v after a refused replace, want what it held before", got)
		}
	})
}
