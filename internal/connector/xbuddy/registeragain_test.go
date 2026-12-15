package xbuddy

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/kernel/admission"
)

// A registration for a printer that already holds a token.
//
// The device listing shows a printer's fingerprint as unit_uid, so a person who
// may only read devices knows it. POST /p/register asks for no credential. In
// mode token and mode both, a caller that sent a known fingerprint was given
// the code of that printer's registration, and the next poll gave it the token.

// machine is the fingerprint of the one printer every case here is about.
const machine = "FP-1"

// enrol takes the printer through the whole handshake and returns its code and
// the token it collected.
func enrol(t *testing.T, r *registrar) (code, token string) {
	t.Helper()

	code, _, err := r.begin(t.Context(), Registration{
		Fingerprint: machine, Serial: "SN-REAL", PrinterType: "MK4", Firmware: "6.4.0",
	})
	require.NoError(t, err)

	if r.mode != ModeNone {
		_, err = r.Approve(t.Context(), code, "user:ada")
		require.NoError(t, err)
	}

	admitted, err := r.complete(t.Context(), code)
	require.NoError(t, err)
	require.NotEmpty(t, admitted.Token)

	return code, admitted.Token
}

// again is a second registration for the printer's fingerprint, from a caller
// that says what it likes about itself.
func again(t *testing.T, r *registrar) string {
	t.Helper()

	code, _, err := r.begin(t.Context(), Registration{
		Fingerprint: machine, Serial: "SN-FORGED", PrinterType: "XL", Firmware: "0.0.1",
	})
	require.NoError(t, err)

	return code
}

func TestASecondRegistrationWaitsForAnOperator(t *testing.T) {
	t.Parallel()

	for _, mode := range []Mode{ModeToken, ModeBoth} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()

			r := newRegistrar(mode, 0)
			held, token := enrol(t, r)

			asked := again(t, r)
			require.NotEqual(t, held, asked, "the caller was given the code of the printer's own registration")

			_, err := r.complete(t.Context(), asked)
			require.ErrorIs(t, err, ErrRegistrationPending, "the caller collected a token nobody approved")

			_, err = r.authenticate(machine, token)
			require.NoError(t, err, "a registration nobody approved disconnected the printer")

			said, ok := r.registrationFor(machine)
			require.True(t, ok)
			require.Equal(t, "SN-REAL", said.Serial, "the caller rewrote what the printer said about itself")

			waiting := r.pending()
			require.Len(t, waiting, 1, "the operator is not shown the request")
			require.Equal(t, asked, waiting[0].Code)

			require.Equal(t, asked, again(t, r), "a caller that retries is given a second code")
			require.Len(t, r.pending(), 1)
		})
	}
}

func TestApprovingTheSecondRegistrationReplacesTheToken(t *testing.T) {
	t.Parallel()

	for _, mode := range []Mode{ModeToken, ModeBoth} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()

			r := newRegistrar(mode, 0)
			held, old := enrol(t, r)
			asked := again(t, r)

			_, err := r.Approve(t.Context(), asked, "user:ada")
			require.NoError(t, err)

			admitted, err := r.complete(t.Context(), asked)
			require.NoError(t, err)
			require.NotEqual(t, old, admitted.Token)

			_, err = r.authenticate(machine, admitted.Token)
			require.NoError(t, err, "the printer the operator approved again was refused")

			_, err = r.authenticate(machine, old)
			require.ErrorIs(t, err, ErrRefused, "the token that was replaced still connects")

			_, err = r.complete(t.Context(), held)
			require.ErrorIs(t, err, ErrUnknownCode, "the code that was replaced still polls")

			require.Empty(t, r.pending())
		})
	}
}

func TestRejectingTheSecondRegistrationLeavesThePrinterAlone(t *testing.T) {
	t.Parallel()

	r := newRegistrar(ModeToken, 0)
	_, token := enrol(t, r)
	asked := again(t, r)

	require.NoError(t, r.Reject(t.Context(), asked))

	_, err := r.authenticate(machine, token)
	require.NoError(t, err, "rejecting the request disconnected the printer")

	_, err = r.complete(t.Context(), asked)
	require.ErrorIs(t, err, ErrUnknownCode)

	require.Empty(t, r.pending())
	require.NotEqual(t, asked, again(t, r), "a rejected code was given out again")
}

// The printer registers again while it waits, and until it has its token that
// is the same handshake. It keeps its code.
func TestAnUnfinishedHandshakeKeepsItsCode(t *testing.T) {
	t.Parallel()

	r := newRegistrar(ModeToken, 0)

	code := again(t, r)
	require.Equal(t, code, again(t, r), "a printer waiting for an operator was given a second code")

	_, err := r.Approve(t.Context(), code, "user:ada")
	require.NoError(t, err)

	require.Equal(t, code, again(t, r), "an approved printer that has no token yet was given a second code")
	require.Empty(t, r.pending())
}

// Mode none and mode fingerprint check no token on the websocket, so a second
// registration has no token to protect and is given the entry it already has.
func TestAModeThatChecksNoTokenGivesTheEntryBack(t *testing.T) {
	t.Parallel()

	for _, mode := range []Mode{ModeNone, ModeFingerprint} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()

			r := newRegistrar(mode, 0)
			held, _ := enrol(t, r)

			require.Equal(t, held, again(t, r))
			require.Empty(t, r.pending())
		})
	}
}

func TestASecondRegistrationThatExpiredIsReplaced(t *testing.T) {
	t.Parallel()

	r := newRegistrar(ModeToken, 0)

	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	r.now = func() time.Time { return now }

	_, token := enrol(t, r)
	asked := again(t, r)

	now = now.Add(defaultRegistrationTTL + time.Minute)

	require.Empty(t, r.pending(), "an expired request is still offered to an operator")

	_, err := r.Approve(t.Context(), asked, "user:ada")
	require.ErrorIs(t, err, ErrUnknownCode, "an expired request was approved")

	fresh := again(t, r)
	require.NotEqual(t, asked, fresh)
	require.Len(t, r.pending(), 1)

	_, err = r.authenticate(machine, token)
	require.NoError(t, err)
}

// An operator who removes the printer withdraws its token, and the request
// that waited beside it goes too. The printer registers again under a code
// nobody was given before.
func TestForgettingThePrinterForgetsTheSecondRegistration(t *testing.T) {
	t.Parallel()

	r := newRegistrar(ModeToken, 0)

	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	r.now = func() time.Time { return now }

	_, old := enrol(t, r)

	now = now.Add(time.Hour)
	asked := again(t, r)

	now = now.Add(time.Hour)
	require.NoError(t, r.forgetDevice(t.Context(), machine, now))

	_, err := r.authenticate(machine, old)
	require.ErrorIs(t, err, ErrRefused, "the printer that was removed still connects")

	require.Empty(t, r.pending(), "a request made before the printer was removed is still offered")

	_, err = r.Approve(t.Context(), asked, "user:ada")
	require.ErrorIs(t, err, ErrUnknownCode)

	require.NotEqual(t, asked, again(t, r), "the printer was given a code somebody else already held")
}

func TestASecondRegistrationIsRestoredByTheNextProcess(t *testing.T) {
	t.Parallel()

	store := newMemoryRegistrations()

	first := newRegistrar(ModeToken, 0)
	require.NoError(t, first.restore(t.Context(), "xbuddy", "printer", store))

	_, old := enrol(t, first)
	asked := again(t, first)

	second := newRegistrar(ModeToken, 0)
	require.NoError(t, second.restore(t.Context(), "xbuddy", "printer", store))

	_, err := second.authenticate(machine, old)
	require.NoError(t, err, "the printer was refused after a restart because a request was waiting beside it")

	waiting := second.pending()
	require.Len(t, waiting, 1)
	require.Equal(t, asked, waiting[0].Code)

	require.Equal(t, asked, again(t, second), "the restart forgot which request was waiting")

	_, err = second.Approve(t.Context(), asked, "user:ada")
	require.NoError(t, err)

	admitted, err := second.complete(t.Context(), asked)
	require.NoError(t, err)

	// The process comes back once more, and only the approved row crosses.
	third := newRegistrar(ModeToken, 0)
	require.NoError(t, third.restore(t.Context(), "xbuddy", "printer", store))

	_, err = third.authenticate(machine, admitted.Token)
	require.NoError(t, err)

	_, err = third.authenticate(machine, old)
	require.ErrorIs(t, err, ErrRefused, "the token that was replaced connects again after a restart")
	require.Len(t, store.rows, 1)
}

// failingWrites is a store that refuses every write while fail is set.
type failingWrites struct {
	*memoryRegistrations

	fail bool
}

var errDiskGone = errors.New("the disk is gone")

func (f *failingWrites) Save(ctx context.Context, record admission.Record) error {
	if f.fail {
		return errDiskGone
	}

	return f.memoryRegistrations.Save(ctx, record)
}

func (f *failingWrites) Replace(ctx context.Context, replaced string, record admission.Record) error {
	if f.fail {
		return errDiskGone
	}

	return f.memoryRegistrations.Replace(ctx, replaced, record)
}

// A request whose row was never stored was answered with an error, so no
// printer shows its code and no operator may be offered it.
func TestASecondRegistrationThatWasNotStoredIsTakenBack(t *testing.T) {
	t.Parallel()

	store := &failingWrites{memoryRegistrations: newMemoryRegistrations()}

	r := newRegistrar(ModeToken, 0)
	require.NoError(t, r.restore(t.Context(), "xbuddy", "printer", store))

	_, token := enrol(t, r)

	store.fail = true

	_, _, err := r.begin(t.Context(), Registration{Fingerprint: machine})
	require.ErrorIs(t, err, errDiskGone)
	require.Empty(t, r.pending(), "a code no caller was given is offered to an operator")

	store.fail = false

	asked := again(t, r)
	require.Len(t, r.pending(), 1)
	require.Contains(t, store.rows, asked, "the request made after the store came back was not stored")

	_, err = r.authenticate(machine, token)
	require.NoError(t, err)
}

// The store refuses the approval, and approving the code again makes the same
// change. Until then the store holds what it held, so a restart is the old
// token and the request still waiting.
func TestAnApprovalTheStoreRefusedIsMadeAgain(t *testing.T) {
	t.Parallel()

	store := &failingWrites{memoryRegistrations: newMemoryRegistrations()}

	r := newRegistrar(ModeToken, 0)
	require.NoError(t, r.restore(t.Context(), "xbuddy", "printer", store))

	held, old := enrol(t, r)
	asked := again(t, r)

	store.fail = true

	_, err := r.Approve(t.Context(), asked, "user:ada")
	require.ErrorIs(t, err, errDiskGone)
	require.True(t, store.rows[held].Approved, "a refused approval removed the row the printer holds")
	require.False(t, store.rows[asked].Approved)

	restarted := newRegistrar(ModeToken, 0)
	require.NoError(t, restarted.restore(t.Context(), "xbuddy", "printer", store.memoryRegistrations))

	_, err = restarted.authenticate(machine, old)
	require.NoError(t, err, "a restart after a refused approval lost the printer's token")
	require.Len(t, restarted.pending(), 1)

	store.fail = false

	_, err = r.Approve(t.Context(), asked, "user:ada")
	require.NoError(t, err)
	require.NotContains(t, store.rows, held, "the replaced row is still stored")
	require.True(t, store.rows[asked].Approved)
}
