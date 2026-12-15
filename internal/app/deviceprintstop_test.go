package app

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/transport/http/httpapi"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/event"
	"github.com/prusa3d/prusa-connect/sdk/fault"
	"github.com/prusa3d/prusa-connect/sdk/transferapi"
)

// lateSession is a printer that can finish a transfer it was told to stop, and
// that holds a command while it is away and runs it when it comes back.
type lateSession struct {
	gatedSession

	// finishAnyway makes Send report the file arrived even when its context
	// was cancelled, as a printer does when TRANSFER_FINISHED crosses the stop.
	finishAnyway bool
	// queued says a command reached the driver, and back lets an absent
	// printer return. ran says whether the printer ran the command.
	queued chan struct{}
	back   chan struct{}
	ran    chan bool
	once   sync.Once
}

// comeBack lets the absent printer return. It may be called more than once.
func (s *lateSession) comeBack() { s.once.Do(func() { close(s.back) }) }

func (s *lateSession) Send(ctx context.Context, _ connectorapi.Upload) error {
	s.started <- struct{}{}

	select {
	case <-s.release:
	case <-ctx.Done():
		if s.finishAnyway {
			<-s.release
		}
	}

	if s.finishAnyway {
		return nil
	}

	return ctx.Err()
}

func (s *lateSession) Do(ctx context.Context, _ connectorapi.Command) (connectorapi.Result, error) {
	if err := ctx.Err(); err != nil {
		s.ran <- false

		return connectorapi.Result{}, err
	}

	s.queued <- struct{}{}

	select {
	case <-s.back:
		s.ran <- true

		return connectorapi.Result{OK: true}, nil
	case <-ctx.Done():
		s.ran <- false

		return connectorapi.Result{}, ctx.Err()
	}
}

// newLateSession is a lateSession whose printer comes back when the test ends,
// so a start still held never outlives it.
func newLateSession(t *testing.T, serial string) *lateSession {
	t.Helper()

	session := &lateSession{
		identity: connectorapi.Identity{Vendor: "Prusa", Model: "COREONE", Serial: serial},
		patches:  make(chan connectorapi.StatePatch),
		started:  make(chan struct{}, 1),
		release:  make(chan struct{}, 1),
		queued:   make(chan struct{}, 1),
		back:     make(chan struct{}),
		ran:      make(chan bool, 1),
	}

	t.Cleanup(session.comeBack)

	return session
}

var bench = httpapi.DevicePrint{Storage: "bench", Source: "part.gcode", Path: "usb/part.gcode"}

// startPrint asks for a print nobody waits for and returns its transfer id.
func startPrint(t *testing.T, plane *devices, who, id string) string {
	t.Helper()

	result, err := plane.StartPrint(t.Context(), who, id, bench)
	require.NoError(t, err)
	require.NotNil(t, result.Transfer)

	return result.Transfer.TransferID
}

// printAndWait asks for a print and waits for it, as a caller over HTTP does.
func printAndWait(t *testing.T, plane *devices, who, id string) <-chan error {
	t.Helper()

	answer := make(chan error, 1)

	go func() {
		_, err := plane.Print(t.Context(), who, id, bench)
		answer <- err
	}()

	return answer
}

// fetchingNow is the one transfer the printer is fetching.
func fetchingNow(t *testing.T, plane *devices, id string) string {
	t.Helper()

	running := plane.transfers.running("device:" + id)
	require.Len(t, running, 1)

	return running[0].TransferID
}

// requireStopped checks the answer a caller of a stopped print gets.
func requireStopped(t *testing.T, answer <-chan error, reason string) {
	t.Helper()

	var err error

	select {
	case err = <-answer:
	case <-time.After(5 * time.Second):
		t.Fatal("the print never answered its caller")
	}

	require.True(t, fault.HasCode(err, connectorapi.TransferFailed.Code()), "got %v", err)

	params := map[string]string{}

	carried, ok := errors.AsType[*fault.Fault](err)
	require.True(t, ok)

	for _, param := range carried.Params() {
		params[param.Key] = param.Value.String()
	}

	require.Equal(t, "stopped", params["event"])
	require.Equal(t, reason, params["reason"])
	require.True(t, sendSettled(err), "a module's copy of a stopped print would be kept to send again")
}

// detachedDone reports whether no print nobody waits for is running.
func detachedDone(plane *devices) bool {
	plane.transfers.mu.Lock()
	defer plane.transfers.mu.Unlock()

	return plane.transfers.detached == 0
}

// A person stops a send-then-print just as the printer reports the file
// finished. The file is on the printer, and the print is not started.
func TestAStoppedPrintNeverStartsWhenTheFileArrivesAnyway(t *testing.T) {
	t.Parallel()

	session := newLateSession(t, "SIM-PRINT-STOP-RACE")
	session.finishAnyway = true

	plane, id, who := planeHolding(t, session, session.patches)

	answer := printAndWait(t, plane, who, id)

	<-session.started

	require.NoError(t, plane.StopTransfer(t.Context(), who, id, fetchingNow(t, plane, id)))

	session.release <- struct{}{}

	requireStopped(t, answer, "a caller stopped the transfer")
	require.Empty(t, session.queued, "the start command was sent for a print a person had stopped")
	require.Empty(t, session.ran, "the start command was sent for a print a person had stopped")
}

// The same print started for a module, which is answered when the transfer
// opens and is not there to be told how it ended.
func TestAStoppedDetachedPrintNeverStartsWhenTheFileArrivesAnyway(t *testing.T) {
	t.Parallel()

	session := newLateSession(t, "SIM-PRINT-STOP-DETACHED")
	session.finishAnyway = true

	plane, id, who := planeHolding(t, session, session.patches)

	transfer := startPrint(t, plane, who, id)

	<-session.started

	require.NoError(t, plane.StopTransfer(t.Context(), who, id, transfer))

	session.release <- struct{}{}

	require.Eventually(t, func() bool {
		return len(session.queued) > 0 || len(session.ran) > 0 || detachedDone(plane)
	}, 5*time.Second, 10*time.Millisecond, "the print never ended")

	require.Empty(t, session.queued, "the start command was sent for a print a person had stopped")
	require.Empty(t, session.ran, "the start command was sent for a print a person had stopped")
}

// A person stops a print while its file is moving. The caller is told the
// transfer was stopped, and not handed a bare cancelled context.
func TestAPrintStoppedWhileItsFileMovesTellsTheCallerItWasStopped(t *testing.T) {
	t.Parallel()

	session := newLateSession(t, "SIM-PRINT-STOP-MOVING")

	plane, id, who := planeHolding(t, session, session.patches)

	answer := printAndWait(t, plane, who, id)

	<-session.started

	require.NoError(t, plane.StopTransfer(t.Context(), who, id, fetchingNow(t, plane, id)))

	session.release <- struct{}{}

	requireStopped(t, answer, "a caller stopped the transfer")
	require.Empty(t, session.queued, "the start command was sent for a print a person had stopped")
}

// A driver that refuses a start because the printer is away sent nothing. The
// command is recorded as failed with its outcome known, so a reader waiting for
// the print, such as a queue, learns at once that it did not start.
func TestAStartRefusedForAnAbsentPrinterIsKnownNotToHaveStarted(t *testing.T) {
	t.Parallel()

	refused := fault.PrinterSessionEnded.New("the printer is not connected")

	status, unknown := settleStatus(t.Context(), connectorapi.Result{}, refused)
	require.Equal(t, event.CommandFailed, status)
	require.False(t, unknown, "a start the driver never sent is recorded as one that may have run")
}

// A transfer a person stopped whose file arrived anyway is recorded as
// cancelled when a print was to start on it, because that print is not
// started. A reader waiting for the print learns from the record that it will
// not come. A plain send is recorded as done, because the file is there.
func TestAStoppedTransferWhoseFileArrivedIsRecordedByWhatFollows(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		starts bool
		state  string
		reason string
	}{
		{name: "print", starts: true, state: event.TransferCancelled, reason: "a caller stopped the transfer"},
		{name: "send", starts: false, state: event.TransferDone, reason: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				plane, bus, _ := planeBusAndGraph(t)

				id := arrive(t, plane, "SIM-STOPPED-ARRIVED")

				entry, err := plane.transfers.begin(transferapi.Record{
					TransferID: "01ARRIVED", Device: "device:" + id, BytesTotal: 4, BytesSent: 4,
					State: transferapi.StateSending, StartedMS: time.Now().UnixMilli(),
				}, "", func() {})
				require.NoError(t, err)

				if tc.starts {
					entry.startsPrint()
				}

				entry.stop("a caller stopped the transfer")
				plane.settleTransferRecord(t.Context(), entry, nil, time.Millisecond)

				frames := bus.awaitTransferFrames(t)

				var settled event.TransferSettled
				require.NoError(t, json.Unmarshal(frames[0].Data, &settled))
				require.Equal(t, tc.state, settled.State)
				require.Equal(t, tc.reason, settled.Reason)
			})
		})
	}
}

// The stop has marked the transfer when the printer reports the file finished,
// and nothing has cancelled the relay yet. The record settles as cancelled, and
// the print is not started.
func TestAStopThatHasNotReachedTheStartYetStillKeepsItBack(t *testing.T) {
	t.Parallel()

	session := newLateSession(t, "SIM-PRINT-STOP-HALFWAY")
	session.finishAnyway = true

	plane, id, who := planeHolding(t, session, session.patches)

	answer := printAndWait(t, plane, who, id)

	<-session.started

	// The mark alone, before the stop cancels the relay.
	entry, found := plane.transfers.find("device:"+id, fetchingNow(t, plane, id))
	require.True(t, found)
	entry.stop("a caller stopped the transfer")

	session.release <- struct{}{}

	requireStopped(t, answer, "a caller stopped the transfer")
	require.Empty(t, session.queued, "the start command was sent for a print a person had stopped")
	require.Empty(t, session.ran, "the start command was sent for a print a person had stopped")
}

// A stop that finds a transfer already settled changes nothing. The record
// keeps the outcome it settled with, and the print that starts on its file is
// not one a person was told they stopped.
func TestAStopAfterTheSettleLeavesTheOutcomeAlone(t *testing.T) {
	t.Parallel()

	entry := &liveTransfer{record: transferapi.Record{
		TransferID: "01LATESTOP", State: transferapi.StateSending, StartedMS: time.Now().UnixMilli(),
	}}
	entry.startsPrint()

	entry.settle(transferapi.StateDone, "", time.Now().UnixMilli())

	require.False(t, entry.stop("a caller stopped the transfer"), "a stop after the settle was taken")

	_, stopped := entry.stopped()
	require.False(t, stopped, "a stop after the settle was recorded")
	require.Equal(t, transferapi.StateDone, entry.snapshot().State)
}

// A stop before the settle decides it. A print's file that arrived settles as
// cancelled with the person's reason, because the print is not started. A plain
// send's file that arrived keeps done, because the file is there.
func TestAStopBeforeTheSettleCancelsAPrintAndLeavesASendDone(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		starts     bool
		wantState  string
		wantReason string
	}{
		{name: "print", starts: true, wantState: transferapi.StateCancelled, wantReason: "a caller stopped the transfer"},
		{name: "send", starts: false, wantState: transferapi.StateDone, wantReason: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			entry := &liveTransfer{record: transferapi.Record{
				TransferID: "01EARLYSTOP", State: transferapi.StateSending, StartedMS: time.Now().UnixMilli(),
			}}
			if tc.starts {
				entry.startsPrint()
			}

			require.True(t, entry.stop("a caller stopped the transfer"))

			settled := entry.settle(transferapi.StateDone, "", time.Now().UnixMilli())
			require.Equal(t, tc.wantState, settled.State)
			require.Equal(t, tc.wantReason, settled.Reason)
		})
	}
}

// The register holds a settled transfer until the goroutine that ran it ends
// it. A stop that finds it there is answered as a stop of a transfer that is
// not running. A 204 would tell the person the stop worked while the print
// starts.
func TestAStopForATransferThatHasJustSettledIsNotAnsweredAsAStop(t *testing.T) {
	t.Parallel()

	session := newLateSession(t, "SIM-PRINT-STOP-LATE")
	plane, id, who := planeHolding(t, session, session.patches)

	entry, err := plane.transfers.begin(transferapi.Record{
		TransferID: "01JUSTSETTLED", Device: "device:" + id, BytesTotal: 4096, BytesSent: 4096,
		State: transferapi.StateSending, StartedMS: time.Now().UnixMilli(),
	}, "", func() {})
	require.NoError(t, err)

	entry.startsPrint()
	entry.settle(transferapi.StateDone, "", time.Now().UnixMilli())

	err = plane.StopTransfer(t.Context(), who, id, "01JUSTSETTLED")
	require.ErrorIs(t, err, ErrNoSuchTransfer)
	require.True(t, fault.HasCode(err, fault.PrinterTransferNotFound.Code()), "got %v", err)
	require.Equal(t, transferapi.StateDone, entry.snapshot().State)
}
