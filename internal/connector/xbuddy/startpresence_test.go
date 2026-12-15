package xbuddy

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// errWriteRefused is what a connection from failingListener answers a write
// with once its test has asked for that.
var errWriteRefused = errors.New("the test refused the write")

// failingListener hands out connections whose writes fail while fail is set.
// The server hijacks the accepted connection for the websocket, so a session
// writes through it, and its reads still arrive.
type failingListener struct {
	net.Listener

	fail *atomic.Bool
}

func (l failingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err //nolint:wrapcheck // the listener's own error, for http.Server to read
	}

	return failingConn{Conn: conn, fail: l.fail}, nil
}

// failingConn is a connection whose writes fail while fail is set.
type failingConn struct {
	net.Conn

	fail *atomic.Bool
}

func (c failingConn) Write(b []byte) (int, error) {
	if c.fail.Load() {
		return 0, errWriteRefused
	}

	return c.Conn.Write(b) //nolint:wrapcheck // the connection's own error, unchanged
}

// startAsked asks for a print and hands back the channel its outcome arrives
// on.
func (h *hostile) startAsked(t *testing.T) chan outcome {
	t.Helper()

	answered := make(chan outcome, 1)

	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), hostileBudget)
		defer cancel()

		result, err := h.session.Do(ctx, connectorapi.Command{
			Verb: VerbStartPrint, Args: map[string]string{"path": "/usb/part.gcode"},
		})
		answered <- outcome{result: result, err: err}
	}()

	return answered
}

// requireNoStartFrame reads the printer's side for a while and fails on a
// START_PRINT frame.
func (h *hostile) requireNoStartFrame(t *testing.T) {
	t.Helper()

	if err := h.client.SetReadDeadline(time.Now().Add(200 * time.Millisecond)); err != nil {
		t.Fatalf("arm the printer's read deadline: %v", err)
	}

	for {
		_, data, err := h.client.ReadMessage()

		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			return
		}

		if err != nil {
			t.Fatalf("read as the printer: %v", err)
		}

		if strings.Contains(string(data), "START_PRINT") {
			t.Fatalf("the printer was sent a start after it came back: %s", data)
		}
	}
}

// requireRefusedAway checks the answer to a start that was never sent because
// the printer was away.
func requireRefusedAway(t *testing.T, err error) {
	t.Helper()

	if !fault.HasCode(err, fault.PrinterSessionEnded.Code()) {
		t.Fatalf("the start answered %v, want %s", err, fault.PrinterSessionEnded.Code())
	}
}

// A start asked for while the printer is away is refused at once. It does not
// wait for the printer, and the printer is not sent it when it comes back.
func TestAStartForAPrinterThatIsAwayIsRefusedAtOnce(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	_ = printer.client.Close()
	printer.awaitDeparture(t)

	answered := printer.startAsked(t)

	select {
	case settled := <-answered:
		requireRefusedAway(t, settled.err)
	case <-time.After(time.Second):
		t.Fatal("a start for a printer that is away waited for it")
	}

	printer.redial(t)
	printer.requireNoStartFrame(t)
}

// A start asked for on one connection waits behind a command the printer has
// not answered, and the connection goes. The caller is told at once, without
// waiting for the printer to come back.
func TestAStartWhoseConnectionWentIsRefusedWithoutAReconnect(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	beep := printer.start(t)
	printer.takeFrame(t)

	started := printer.startAsked(t)
	printer.awaitQueued(t, 1)

	_ = printer.client.Close()
	_, _ = printer.await(t, beep)

	select {
	case settled := <-started:
		requireRefusedAway(t, settled.err)
	case <-time.After(2 * time.Second):
		t.Fatal("a start whose connection went waited for the printer to come back")
	}
}

// A start asked for on one connection waits behind a command the printer has
// not answered, and the connection goes. When the printer comes back, the start
// is not sent on the new connection, and its caller is told it was not sent.
func TestAStartWhoseConnectionWentIsNotSentWhenThePrinterComesBack(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	beep := printer.start(t)
	printer.takeFrame(t)

	started := printer.startAsked(t)
	printer.awaitQueued(t, 1)

	_ = printer.client.Close()
	_, _ = printer.await(t, beep)

	printer.redial(t)

	_, err := printer.await(t, started)
	requireRefusedAway(t, err)

	printer.requireNoStartFrame(t)
}

// The pump is handed a start that was asked on a connection that is not the
// current one, as after a failed write. It refuses the start and does not send
// it on the current connection.
func TestAStartIsNotWrittenOnAConnectionOtherThanTheOneItWasAskedOn(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	pending, err := printer.session.build(connectorapi.Command{
		Verb: VerbStartPrint, Args: map[string]string{"path": "/usb/part.gcode"},
	}, wireTable[VerbStartPrint])
	if err != nil {
		t.Fatalf("build the start: %v", err)
	}

	pending.asked = &link{gone: make(chan struct{})}
	go printer.session.deliver(pending)

	select {
	case settled := <-pending.result:
		requireRefusedAway(t, settled.err)
	case <-time.After(2 * time.Second):
		t.Fatal("the start asked on another connection was not refused")
	}

	printer.requireNoStartFrame(t)
}

// A start whose write fails on the connection it was asked on is refused at
// once. It is never sent on the next connection, so its caller does not wait
// for the printer to come back or for its own deadline.
func TestAStartWhoseWriteFailedIsRefusedWithoutAReconnect(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)
	printer.failWrites.Store(true)

	started := printer.startAsked(t)

	select {
	case settled := <-started:
		requireRefusedAway(t, settled.err)
	case <-time.After(2 * time.Second):
		t.Fatal("a start whose write failed waited for the printer to come back")
	}
}
