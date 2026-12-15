package xbuddy

import (
	"context"
	"time"
)

// What a registration for a printer that already holds a token is answered
// with. The handshake itself is in registration.go.

// asksAgainLocked reports whether a new registration for this entry's
// fingerprint has to wait for an operator. The caller holds the lock.
//
// It does once the printer has collected its token, in a mode that checks the
// token. From then on the token is the credential. A caller that knows the
// fingerprint has proved nothing, because the device listing shows it as
// unit_uid to anyone who can read a device. Handing that caller the code of
// the entry would hand it the printer's token at the next poll.
//
// Mode none and mode fingerprint check no token, so there is nothing to keep
// back and the printer is given the entry it already has.
func (r *registrar) asksAgainLocked(item *entry) bool {
	return item.completed && r.checksToken()
}

// checksToken reports whether the configured mode asks a printer for its token
// on the websocket.
func (r *registrar) checksToken() bool {
	return r.mode == ModeToken || r.mode == ModeBoth
}

// registerAgainLocked answers a registration for a fingerprint whose printer
// already holds a token. It gives the caller a code of its own that an
// operator has to approve, and leaves held as it is. The caller holds the lock.
//
// held keeps its token until the operator decides, so a caller that knows a
// fingerprint cannot disconnect the printer by registering. A caller that
// retries gets the code it was given, as a first registration does.
func (r *registrar) registerAgainLocked(held *entry, meta Registration) (issued, []storeWrite, error) {
	var writes []storeWrite

	if waiting := held.successor; waiting != nil {
		if !r.expiredLocked(waiting) {
			waiting.Serial = meta.Serial
			waiting.PrinterType = meta.PrinterType
			waiting.Firmware = meta.Firmware

			return issued{code: waiting.Code}, []storeWrite{r.saveLocked(waiting)}, nil
		}

		r.forgetLocked(waiting)

		writes = append(writes, r.forgetStoredLocked(waiting))
	}

	item, err := r.mintLocked(meta)
	if err != nil {
		return issued{}, writes, err
	}

	held.successor = item

	return issued{code: item.Code, waiting: item}, append(writes, r.saveLocked(item)), nil
}

// unissue takes back a waiting registration whose write failed. It takes no
// lock and is called with none held.
//
// The caller was answered with an error and holds no code. Left in the table,
// the entry would be a code in the operator's list that no printer shows.
func (r *registrar) unissue(ctx context.Context, item *entry) {
	if item == nil {
		return
	}

	r.mu.Lock()
	r.forgetLocked(item)
	write := r.forgetStoredLocked(item)
	r.mu.Unlock()

	// The row is there only when another write of the same request was the one
	// that failed. A removal that fails too leaves a waiting row, and a waiting
	// row stops being usable after a day.
	_ = write.run(ctx)
}

// settle forgets which row a registration took the place of, once the store
// has removed that row. It takes no lock and is called with none held.
func (r *registrar) settle(code string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if item, ok := r.byCode[code]; ok {
		item.replaces = ""
	}
}

// forgetWaitingLocked forgets the request that waits beside held, when it was
// made before issuedBefore, and hands back the write that removes its row. The
// caller holds the lock and is removing held.
//
// Kept, the request would take the fingerprint. The printer would then be
// given its code the next time it registered, whoever had asked for that code.
func (r *registrar) forgetWaitingLocked(held *entry, issuedBefore time.Time) []storeWrite {
	waiting := held.successor
	if waiting == nil || !waiting.issuedAt.Before(issuedBefore) {
		return nil
	}

	r.forgetLocked(waiting)

	return []storeWrite{r.forgetStoredLocked(waiting)}
}
