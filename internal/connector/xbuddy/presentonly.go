package xbuddy

import (
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// A presentOnly verb, the print start, goes only on the connection that was up
// when it was asked for. It never waits for a printer that is away, and it is
// never sent after the printer comes back.

// askOnCurrent records the connection a presentOnly verb is asked on, and
// refuses it at once when the printer is away.
func (s *Session) askOnCurrent(pending *call, form verb) error {
	if !form.presentOnly {
		return nil
	}

	s.mu.Lock()
	pending.asked = s.current
	s.mu.Unlock()

	if pending.asked == nil {
		return refuseAway(pending.verb)
	}

	return nil
}

// askedGone closes when the connection a presentOnly verb was asked on goes,
// and is nil for every other verb.
func (c *call) askedGone() <-chan struct{} {
	if c.asked == nil {
		return nil
	}

	return c.asked.gone
}

// refuseUnwritten settles a presentOnly call whose connection went before it
// was written. A call already written is left to the answer its connection
// gives.
func (c *call) refuseUnwritten() {
	if c.wire.CompareAndSwap(callQueued, callAbandoned) {
		c.settle(outcome{err: refuseAway(c.verb)})
	}
}

// refuseAway is the answer to a presentOnly verb asked for while the printer
// was away, or whose connection went before it was written, or whose write
// failed. Nothing was sent, and nothing is sent when the printer comes back.
func refuseAway(verb connectorapi.Capability) error {
	return fault.PrinterSessionEnded.
		New("the printer is not connected, and " + verb.String() + " is only sent to a printer that is")
}
