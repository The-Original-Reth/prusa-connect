package xbuddy

import "time"

// running is one G-code command the printer accepted and is still carrying out.
//
// The firmware answers a G frame with ACCEPTED, keeps the command until every
// line of it has run, and only then sends FINISHED or FAILED. A command of any
// kind that arrives in between is refused with no reason
// (Prusa-Firmware-Buddy src/connect/planner.cpp, Planner::command), which
// reaches the caller as COMMAND_REFUSED_WITHOUT_REASON.
type running struct {
	id uint32
	// over closes when the printer reports the command ended.
	over chan struct{}
}

// awaitRunning holds the queue while the printer is still carrying out the
// G-code command it accepted, because it refuses every command until that one
// ends. See running.
//
// The hold is bounded by the command deadline, so a G-code that runs longer,
// or a printer that never says it finished, delays the next command and does
// not stop it. A connection that goes ends the hold too: M999 restarts the
// printer, and a printer that comes back has nothing running.
func (s *Session) awaitRunning(id uint32, current *link) {
	s.mu.Lock()
	held := s.running
	s.mu.Unlock()

	if held == nil || held.id != id {
		return
	}

	defer s.stopRunning(held)

	overdue := time.NewTimer(s.commandDeadline)
	defer overdue.Stop()

	select {
	case <-held.over:
	case <-overdue.C:
	case <-current.gone:
	case <-s.done:
	}
}

// stopRunning forgets a command the pump no longer waits for. An event for it
// that arrives later then finds nothing.
func (s *Session) stopRunning(held *running) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running == held {
		s.running = nil
	}
}
