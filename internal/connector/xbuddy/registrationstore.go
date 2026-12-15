package xbuddy

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/prusa3d/prusa-connect/internal/kernel/admission"
)

// Where the registration table meets the store it survives a restart in.
//
// The table is one lock over a whole fleet and the store is a database or a
// disk, so the two are kept apart. Every write here is decided under the lock
// and made with the lock released, and it carries the order the table gave it.

// storeWrite is one write this table has decided on and has not made yet.
//
// A write made under the lock holds every handshake, every authentication and
// the operator's listing behind it for as long as the store takes. Made with
// the lock released, a slow store holds up the printer it is writing about and
// nobody else.
//
// Everything the write needs is copied into it, because the table it came out
// of may have moved on by the time it runs.
type storeWrite struct {
	store     admission.Store
	connector string
	// record is the row to write and forget is the code to remove. A write sets
	// one of the two. replaces is the code record takes the place of, and a
	// write that names one makes both changes together.
	record   admission.Record
	forget   string
	replaces string
	// after closes when the write before this one about the same registration
	// has landed, and is nil for the first. mine closes when this one has.
	//
	// The order is per registration and never across the table, so two
	// decisions about one printer reach the store in the order the table took
	// them and a slow write about one printer delays nobody else. Without it a
	// rejection overtakes the save in front of it and the row it removed is
	// written back.
	after <-chan struct{}
	mine  chan struct{}
}

// run makes the write. The zero value is what a driver with no store owes, and
// it does nothing.
func (w storeWrite) run(ctx context.Context) error {
	if w.mine == nil {
		return nil
	}

	// Closed on every path, the one that gives up included. The write behind
	// this one is waiting for it, and a turn nobody releases stalls that
	// registration for as long as the process runs.
	defer close(w.mine)

	if w.after != nil {
		select {
		case <-w.after:
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	switch {
	case w.forget != "":
		return w.store.Forget(ctx, w.connector, w.forget)
	case w.replaces != "":
		return w.store.Replace(ctx, w.replaces, w.record)
	default:
		return w.store.Save(ctx, w.record)
	}
}

// runWrites makes several writes in the order the table gave them out.
//
// Every one is made, even after one has failed, because each holds a turn the
// writes behind it are waiting for. The failures are joined, so a caller reads
// what went wrong rather than the first of it.
func runWrites(ctx context.Context, writes []storeWrite) error {
	var failures []error

	for _, write := range writes {
		if err := write.run(ctx); err != nil {
			failures = append(failures, err)
		}
	}

	return errors.Join(failures...)
}

// queueLocked puts one more write at the end of this registration's queue and
// returns the two ends of the handover. The caller holds the lock.
func queueLocked(item *entry) (after <-chan struct{}, mine chan struct{}) {
	previous := item.lastWrite
	mine = make(chan struct{})
	item.lastWrite = mine

	return previous, mine
}

// saveLocked is the write that stores one entry, and the zero write for a
// driver with no store. The caller holds the lock and makes the write with the
// lock released.
func (r *registrar) saveLocked(item *entry) storeWrite {
	if r.store == nil {
		return storeWrite{}
	}

	after, mine := queueLocked(item)

	// item.replaces is set until Approve has seen this write land. A write
	// that failed is then made again by the next save of this entry, whichever
	// call makes it.
	return storeWrite{
		store:     r.store,
		connector: r.connector,
		record:    item.recordOf(r.connector, r.kind),
		replaces:  item.replaces,
		after:     after,
		mine:      mine,
	}
}

// forgetStoredLocked is the write that removes one entry from the store. The
// caller holds the lock.
func (r *registrar) forgetStoredLocked(item *entry) storeWrite {
	if r.store == nil {
		return storeWrite{}
	}

	after, mine := queueLocked(item)

	return storeWrite{
		store:     r.store,
		connector: r.connector,
		forget:    item.Code,
		after:     after,
		mine:      mine,
	}
}

// restore reads the table this connector left behind and makes it this
// process's table.
//
// Every credential comes back with it, which is the whole point: a printer an
// operator approved before the restart presents the token it was issued and is
// admitted, with nobody deciding anything a second time. What does not come
// back is the plaintext of a token this process did not mint; see
// entry.tokenHash and complete.
//
// A registration nobody approved and whose code has run out is dropped here
// rather than loaded and ignored, so the table this process serves is the table
// it would have had if it had never stopped.
//
// It is the one path that reaches the store with the table locked, because the
// host calls it before the handler is mounted and no printer can be waiting for
// the lock. Every other write is taken under the lock and made without it: see
// storeWrite.
func (r *registrar) restore(ctx context.Context, connector, kind string, store admission.Store) error {
	if store == nil {
		return nil
	}

	records, err := store.Load(ctx, connector)
	if err != nil {
		return fmt.Errorf("read the registrations of %s: %w", connector, err)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.store, r.connector, r.kind = store, connector, kind

	now := r.now()

	// Approved rows first, in the order they were registered. The row a printer
	// holds a token for is then read before the one that waits beside it.
	slices.SortStableFunc(records, func(a, b admission.Record) int {
		switch {
		case a.Approved == b.Approved:
			return 0
		case a.Approved:
			return -1
		default:
			return 1
		}
	})

	for _, record := range records {
		item := entryOf(record)

		if item.seq > r.seq {
			r.seq = item.seq
		}

		if record.Expired(now) || !r.restoreLocked(item) {
			if err = store.Forget(ctx, connector, record.Code); err != nil {
				return err
			}
		}
	}

	// The rows were not read oldest first, and the oldest entry owns a prefix.
	r.reindexPrefixesLocked()

	return nil
}

// restoreLocked puts one stored entry back in the table, and reports false for
// one the table has no place for. The caller holds the lock and has sorted the
// rows as restore describes.
//
// A fingerprint has one entry, and one more that waits for an operator beside
// it. The store holds one approved row for a fingerprint, so a row with no
// place is a waiting one: its code ran out of use when the mode changed, or a
// newer request took its place.
func (r *registrar) restoreLocked(item *entry) bool {
	held, taken := r.byFingerprint[item.Fingerprint]

	switch {
	case !taken:
		r.fileLocked(item)
	case !item.Approved && held.successor == nil && r.asksAgainLocked(held):
		held.successor = item
	default:
		return false
	}

	r.byCode[item.Code] = item

	if item.Approved {
		r.allowLocked(item)
	}

	return true
}
