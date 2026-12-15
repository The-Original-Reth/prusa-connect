package main

import (
	"strconv"
	"testing"
	"time"
)

func TestJobFrames(t *testing.T) {
	t.Parallel()

	cases := []struct {
		printFor, cadence time.Duration
		want              int
	}{
		{5 * time.Minute, time.Second, 300},
		{0, time.Second, 0},
		{time.Minute, 0, 0},
		{time.Millisecond, time.Second, 1},
	}

	for _, c := range cases {
		if got := jobFrames(c.printFor, c.cadence); got != c.want {
			t.Errorf("jobFrames(%v, %v) = %d, want %d", c.printFor, c.cadence, got, c.want)
		}
	}
}

// -tagged needs a model with an NFC reader, and gives each printer its own
// spool.
func TestBuildTagged(t *testing.T) {
	t.Parallel()

	opts := options{url: "http://127.0.0.1:1", model: "COREONE", serial: "SIM", count: 2, tagged: true}

	printers, err := build(opts, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	first, _ := printers[0].Spool("0")
	second, _ := printers[1].Spool("0")

	if first.Tag == nil || second.Tag == nil || first.Tag.InstanceUUID == second.Tag.InstanceUUID {
		t.Errorf("the printers hold %+v and %+v, want two tagged spools", first.Tag, second.Tag)
	}

	opts.model = "MK4"
	if _, err = build(opts, nil); err == nil {
		t.Error("an MK4 took a tagged spool")
	}
}

// -filament reports the tree shape and puts the type in every head, one on an
// MK4S and five on an XL, so a change of filament has something to unload.
func TestBuildFilament(t *testing.T) {
	t.Parallel()

	for model, heads := range map[string]int{"MK4S": 1, "XL": 5} {
		opts := options{url: "http://127.0.0.1:1", model: model, serial: "SIM", count: 1, filament: "PETG"}

		printers, err := build(opts, nil)
		if err != nil {
			t.Fatalf("%s: build: %v", model, err)
		}

		for head := range heads + 1 {
			spool, ok := printers[0].Spool(strconv.Itoa(head))
			if want := head < heads; ok != want || (want && spool.Material != "PETG") {
				t.Errorf("%s: head %d holds %+v (a tool: %v), want PETG in %d heads", model, head, spool, ok, heads)
			}
		}
	}
}
