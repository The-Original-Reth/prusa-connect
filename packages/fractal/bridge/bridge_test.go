package bridge_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/prusa3d/fractal-link/bridge"

	"github.com/prusa3d/prusa-connect/sdk/busapi"
	"github.com/prusa3d/prusa-connect/sdk/event"
	"github.com/prusa3d/prusa-connect/sdk/fractal"
	fractalnode "github.com/prusa3d/prusa-connect/sdk/fractal/node"
)

// build returns a bridge on the fake host and the fake node, with the clock
// now and the principal "node:hq".
func build(t *testing.T, fleet *fakeFleet, node *fakeNode, now func() time.Time) *bridge.Bridge {
	t.Helper()

	made, err := bridge.New(bridge.Config{
		Fleet:     fleet,
		Nodes:     node,
		Mapping:   mapping(t),
		Principal: func(fractal.NodePath) string { return "node:hq" },
		Now:       now,
	})
	if err != nil {
		t.Fatalf("build the bridge: %v", err)
	}

	return made
}

// fixed returns a clock that always returns at, so a test knows the timestamp
// of every report.
func fixed(at time.Time) func() time.Time {
	return func() time.Time { return at }
}

// TestABridgeRefusesWhatItCannotRunWithout: New returns ErrNoFleet, ErrNoNode
// or ErrNoMapping for a Config that lacks the Fleet, the Node or the Mapping.
func TestABridgeRefusesWhatItCannotRunWithout(t *testing.T) {
	t.Parallel()

	held := mapping(t)

	for name, tc := range map[string]struct {
		cfg  bridge.Config
		want error
	}{
		"no fleet":   {cfg: bridge.Config{Nodes: newNode(), Mapping: held}, want: bridge.ErrNoFleet},
		"no node":    {cfg: bridge.Config{Fleet: newFleet(), Mapping: held}, want: bridge.ErrNoNode},
		"no mapping": {cfg: bridge.Config{Fleet: newFleet(), Nodes: newNode()}, want: bridge.ErrNoMapping},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := bridge.New(tc.cfg); err != tc.want { //nolint:errorlint // the sentinel itself.
				t.Fatalf("New returned %v, want %v", err, tc.want)
			}
		})
	}
}

// TestAPrinterNodeHasOnePrinter: the bridge asks for the node of the printer
// and registers every interface of the mapping table on it, one instance of
// each, with the instance id 1.
func TestAPrinterNodeHasOnePrinter(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer(printerOne, telemetry()))
	node := newNode()

	if err := build(t, fleet, node, fixed(at())).Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	type shape struct {
		Nodes     []string
		Instances map[fractal.InterfaceName]fractal.InstanceID
	}

	got := shape{Nodes: node.nodes(), Instances: map[fractal.InterfaceName]fractal.InstanceID{}}

	for _, inst := range node.instances {
		got.Instances[inst.Name] = inst.Instance

		if inst.device != printerOne {
			t.Errorf("%s is registered on the node of %s, want %s", inst.Name, inst.device, printerOne)
		}

		if inst.Definition == nil {
			t.Errorf("%s is registered with no definition, so the Fractal node cannot validate its messages", inst.Name)
		}
	}

	want := shape{
		Nodes: []string{printerOne},
		Instances: map[fractal.InterfaceName]fractal.InstanceID{
			"Device1":           instanceOne,
			"UpgradableDevice1": instanceOne,
			"Printer1":          instanceOne,
			"FDMPrinter1":       instanceOne,
			"FDMPrinterHead1":   instanceOne,
			"PrintJob1":         instanceOne,
			"FDMPrintJob1":      instanceOne,
		},
	}

	if !reflect.DeepEqual(got, want) || len(node.instances) != len(want.Instances) {
		t.Fatalf("the bridge registered %+v in %d instances, want %+v", got, len(node.instances), want)
	}
}

// TestADeviceWhoseIdentifierIsNotAnInstanceIDIsNotShown: when the identifier
// of a device is not a valid Interface Instance ID, the bridge registers no
// interface for that device. The network would refuse such an instance.
func TestADeviceWhoseIdentifierIsNotAnInstanceIDIsNotShown(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer("not a name", telemetry()))
	node := newNode()

	if err := build(t, fleet, node, fixed(at())).Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	if len(node.instances) != 0 {
		t.Fatalf("%d interface instances are registered for a device whose identifier is not valid, want 0",
			len(node.instances))
	}
}

// TestTheFirstReportCarriesTheWholeReading: the first flush of a device sends
// every property of every interface, with the values converted.
func TestTheFirstReportCarriesTheWholeReading(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer(printerOne, telemetry()))
	node := newNode()
	made := build(t, fleet, node, fixed(at()))

	if err := made.Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	made.Flush(t.Context())

	for name, want := range map[fractal.InterfaceName]fractal.Props{
		"Printer1": {
			"state": json.RawMessage(`"PRINTING"`),
			"speed": json.RawMessage(`100`),
		},
		"FDMPrinterHead1": {
			"tempNozzle":     json.RawMessage(`214.8`),
			"targetNozzle":   json.RawMessage(`230`),
			"material":       json.RawMessage(`"PETG"`),
			"fanExtruder":    json.RawMessage(`7000`),
			"fanPrint":       json.RawMessage(`5200`),
			"nozzleType":     json.RawMessage(`null`),
			"nozzleDiameter": json.RawMessage(`0.4`),
			"nozzleHighFlow": json.RawMessage(`false`),
		},
		"Device1": {
			"vendor":       json.RawMessage(`"Prusa Research"`),
			"type":         json.RawMessage(`"printer"`),
			"model":        json.RawMessage(`"MK4"`),
			"serialNumber": json.RawMessage(`"SN01K3Q7"`),
			"uuid":         json.RawMessage(`null`),
		},
	} {
		instance := instanceOne
		if name == "FDMPrinterHead1" {
			instance = instanceOne
		}

		seen := node.seenOf(name, instance)
		if len(seen) != 1 {
			t.Fatalf("the bridge sent %d reports for %s, want 1", len(seen), name)
		}

		comparePropsExactly(t, name, seen[0].props, want)

		if seen[0].at != fractal.TimestampOf(at()) {
			t.Errorf("the timestamp of the %s report is %d, want %d", name, seen[0].at, fractal.TimestampOf(at()))
		}
	}
}

// comparePropsExactly fails the test when the report lacks a wanted property,
// has another value for one, or has a property the test did not name.
func comparePropsExactly(t *testing.T, name fractal.InterfaceName, got, want fractal.Props) {
	t.Helper()

	for prop, value := range want {
		held, sent := got[prop]
		if !sent {
			t.Errorf("%s.%s was not reported", name, prop)

			continue
		}

		if string(held) != string(value) {
			t.Errorf("%s.%s is %s, want %s", name, prop, held, value)
		}
	}

	for prop := range got {
		if _, named := want[prop]; !named {
			t.Errorf("%s.%s was reported, and the test does not expect it", name, prop)
		}
	}
}

// TestOnlyWhatMovedTravels: a second flush of a device that did not change
// sends no report. After one reading changes, the flush sends a report with
// that one property and the time of the reading (fractal.md, Reported
// Properties Message).
func TestOnlyWhatMovedTravels(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer(printerOne, telemetry()))
	node := newNode()
	made := build(t, fleet, node, fixed(at()))

	if err := made.Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	made.Flush(t.Context())

	first := len(node.seen())

	made.Flush(t.Context())

	if len(node.seen()) != first {
		t.Fatalf("a flush of a device that did not change sent %d reports, want 0",
			len(node.seen())-first)
	}

	made.Sample(t.Context(), printerOne, "/tools/0/nozzle_temp", json.RawMessage(`215.4`), at().Add(time.Second))
	made.Flush(t.Context())

	sent := node.seenOf("FDMPrinterHead1", instanceOne)
	if len(sent) != 2 {
		t.Fatalf("the bridge sent %d reports for the print head, want 2", len(sent))
	}

	comparePropsExactly(t, "FDMPrinterHead1", sent[1].props,
		fractal.Props{"tempNozzle": json.RawMessage(`215.4`)})

	if want := fractal.TimestampOf(at().Add(time.Second)); sent[1].at != want {
		t.Errorf("the timestamp of the report is %d, want the time of the reading %d", sent[1].at, want)
	}
}

// TestABurstBecomesOneReportAndTheLastValueWins: many readings of one path
// between two flushes become one report, with the last value.
func TestABurstBecomesOneReportAndTheLastValueWins(t *testing.T) {
	t.Parallel()

	const samples = 100

	fleet := newFleet(printer(printerOne, telemetry()))
	node := newNode()
	made := build(t, fleet, node, fixed(at()))

	if err := made.Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	made.Flush(t.Context())

	before := len(node.seen())

	for i := range samples {
		made.Sample(t.Context(), printerOne, "/tools/0/nozzle_temp",
			json.RawMessage(fmt.Sprintf("%d.5", 200+i)), at().Add(time.Duration(i)*time.Millisecond))
	}

	made.Flush(t.Context())

	sent := node.seen()[before:]
	if len(sent) != 1 {
		t.Fatalf("%d readings became %d reports, want 1", samples, len(sent))
	}

	want := json.RawMessage(fmt.Sprintf("%d.5", 200+samples-1))
	if held := sent[0].props["tempNozzle"]; string(held) != string(want) {
		t.Fatalf("the report has the value %s, want the last value %s", held, want)
	}
}

// TestAPathNothingReadsIsDropped: a reading at a path that no property of the
// mapping table reads causes no report.
func TestAPathNothingReadsIsDropped(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer(printerOne, telemetry()))
	node := newNode()
	made := build(t, fleet, node, fixed(at()))

	if err := made.Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	made.Flush(t.Context())

	before := len(node.seen())

	made.Sample(t.Context(), printerOne, "/dialog/title", json.RawMessage(`"Insert filament"`), at())
	made.Flush(t.Context())

	if len(node.seen()) != before {
		t.Fatalf("a reading at a path no property reads caused %d reports, want 0", len(node.seen())-before)
	}
}

// TestAWindowOfTheEventStreamReachesTheDevices: Window stores the reading of
// each telemetry envelope. It ignores a reading at a path no property reads,
// an envelope that is not valid JSON, and one whose subject is not a device.
func TestAWindowOfTheEventStreamReachesTheDevices(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer(printerOne, telemetry()))
	node := newNode()
	made := build(t, fleet, node, fixed(at()))

	if err := made.Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	made.Flush(t.Context())

	window := busapi.Window{Telemetry: []json.RawMessage{
		envelope(t, bridge.TelemetrySampled, printerOne,
			`{"path":"/speed","value":80}`, at().Add(time.Second)),
		envelope(t, bridge.TelemetrySampled, printerOne,
			`{"path":"/dialog/title","value":"x"}`, at().Add(time.Second)),
		json.RawMessage(`{ not an envelope`),
		envelopeAbout(t, bridge.TelemetrySampled, "storage:"+printerOne,
			`{"path":"/speed","value":90}`, at().Add(2*time.Second)),
		envelopeAbout(t, bridge.TelemetrySampled, printerOne,
			`{"path":"/speed","value":90}`, at().Add(2*time.Second)),
	}}

	if err := made.Window(t.Context(), window); err != nil {
		t.Fatalf("take one window: %v", err)
	}

	made.Flush(t.Context())

	sent := node.seenOf("Printer1", instanceOne)
	if len(sent) != 2 {
		t.Fatalf("the bridge sent %d reports for Printer1, want 2", len(sent))
	}

	comparePropsExactly(t, "Printer1", sent[1].props, fractal.Props{"speed": json.RawMessage(`80`)})
}

// envelope returns one event envelope about a device as the host encodes it,
// with the subject device:<id>.
func envelope(t *testing.T, kind, device, data string, when time.Time) json.RawMessage {
	t.Helper()

	subject, err := event.NewOrigin(event.KindDevice, device)
	if err != nil {
		t.Fatalf("name the device: %v", err)
	}

	return envelopeAbout(t, kind, subject.String(), data, when)
}

// envelopeAbout returns one event envelope with any subject.
func envelopeAbout(t *testing.T, kind, subject, data string, when time.Time) json.RawMessage {
	t.Helper()

	encoded, err := json.Marshal(event.Envelope{
		SpecVersion: event.SpecVersion,
		ID:          "01K3Q7X8N4B2VJ5R0YH6M9CDEF",
		Type:        kind,
		Time:        when,
		Subject:     subject,
		Data:        json.RawMessage(data),
	})
	if err != nil {
		t.Fatalf("encode one envelope: %v", err)
	}

	return encoded
}

// TestADurableEventReadsThatDeviceAgain: when an event names a device the
// bridge does not know, the bridge reads that device from the host at once and
// does not wait for the next listing.
func TestADurableEventReadsThatDeviceAgain(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer(printerOne, telemetry()))
	node := newNode()
	made := build(t, fleet, node, fixed(at()))

	if err := made.Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	fleet.devices[printerTwo] = printer(printerTwo, telemetry())
	fleet.order = append(fleet.order, printerTwo)

	window := busapi.Window{Events: []json.RawMessage{
		envelope(t, "com.prusa.connect.device.arrived", printerTwo, `{}`, at()),
	}}

	if err := made.Window(t.Context(), window); err != nil {
		t.Fatalf("take one window: %v", err)
	}

	if present, held := made.Devices()[printerTwo]; !held || !present {
		t.Fatal("the bridge does not know the device the event named")
	}
}

// TestAResyncWindowReadsTheWholeListing: a window with Resync set means the
// subscription missed events, so the bridge reads the whole device listing
// again.
func TestAResyncWindowReadsTheWholeListing(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer(printerOne, telemetry()), printer(printerTwo, telemetry()))
	node := newNode()
	made := build(t, fleet, node, fixed(at()))

	if err := made.Window(t.Context(), busapi.Window{Resync: true}); err != nil {
		t.Fatalf("take one window: %v", err)
	}

	held := made.Devices()
	if len(held) != 2 {
		t.Fatalf("the bridge knows %d devices after a resync, want 2", len(held))
	}
}

// TestAFullReportIsTheWholeState: Snapshot returns every property of the
// interface, and the result passes the interface definition. The next flush
// sends nothing, because no value changed after the snapshot (fractal.md, Full
// State Report Request Message).
func TestAFullReportIsTheWholeState(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer(printerOne, telemetry()))
	node := newNode()
	made := build(t, fleet, node, fixed(at()))

	if err := made.Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	owner := node.owner(t, "FDMPrinter1", instanceOne)

	props, _, err := owner.Snapshot(t.Context())
	if err != nil {
		t.Fatalf("take a full report: %v", err)
	}

	definition := node.definition(t, "FDMPrinter1", instanceOne)
	if len(props) != definition.NumProperties() {
		t.Fatalf("the snapshot has %d properties, want all %d of the interface",
			len(props), definition.NumProperties())
	}

	if err = definition.ValidateREP(props); err != nil {
		t.Fatalf("the snapshot does not pass the interface definition: %v", err)
	}

	made.Flush(t.Context())

	if sent := node.seenOf("FDMPrinter1", instanceOne); len(sent) != 0 {
		t.Fatalf("a flush after a snapshot sent %d reports, want 0", len(sent))
	}
}

// TestAFullReportDuringAFlushLeavesTheLatestValue: a full report requested
// while a flush is sending an older value reaches the node above after that
// value. The node above then holds the latest value, and no later flush has
// to resend it.
func TestAFullReportDuringAFlushLeavesTheLatestValue(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer(printerOne, telemetry()))
	node := newNode()
	made := build(t, fleet, node, fixed(at()))

	if err := made.Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	made.Flush(t.Context())

	instance := instanceOne
	owner := node.owner(t, "Printer1", instance)
	handle := node.handles[key(printerOne, "Printer1", instance)]
	answered := make(chan struct{})

	// The flush has taken speed 50 and is sending it when the speed changes
	// to 120 and the node above asks for the full state. The Fractal node
	// sends the full report as soon as Snapshot returns.
	node.mu.Lock()
	node.beforeReport = func() {
		made.Sample(t.Context(), printerOne, "/speed", json.RawMessage(`120`), at().Add(2*time.Second))

		go func() {
			defer close(answered)

			props, _, err := owner.Snapshot(t.Context())
			if err != nil {
				t.Errorf("take a full report: %v", err)

				return
			}

			if err = handle.Report(t.Context(), props, 0); err != nil {
				t.Errorf("send the full report: %v", err)
			}
		}()

		select {
		case <-answered:
		case <-time.After(100 * time.Millisecond):
		}
	}
	node.mu.Unlock()

	made.Sample(t.Context(), printerOne, "/speed", json.RawMessage(`50`), at().Add(time.Second))
	made.Flush(t.Context())
	<-answered

	made.Flush(t.Context())

	above := fractal.Props{}
	for _, sent := range node.seenOf("Printer1", instance) {
		maps.Copy(above, sent.props)
	}

	latest, _, err := made.Snapshot(printerOne, "Printer1")
	if err != nil {
		t.Fatalf("take a full report: %v", err)
	}

	if !reflect.DeepEqual(above, latest) {
		t.Errorf("the node above holds %s, want the latest state %s", above, latest)
	}
}

// TestAFullReportLeavesItsTimeToTheNode: Snapshot returns no time, so the
// Fractal node stamps the full report with the time it read the state
// (fractal.md, Reported Properties Message). The time of the newest reading is
// when the state last changed, which is earlier.
func TestAFullReportLeavesItsTimeToTheNode(t *testing.T) {
	t.Parallel()

	for name, later := range map[string]bool{
		"after the first reading": false,
		"after a later reading":   true,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			node := newNode()
			made := build(t, newFleet(printer(printerOne, telemetry())), node, fixed(at()))

			if err := made.Sync(t.Context()); err != nil {
				t.Fatalf("read the devices: %v", err)
			}

			if later {
				made.Sample(t.Context(), printerOne, "/speed", json.RawMessage(`80`), at().Add(time.Second))
			}

			owner := node.owner(t, "Printer1", instanceOne)

			_, stamp, err := owner.Snapshot(t.Context())
			if stamp != 0 || err != nil {
				t.Fatalf("Snapshot returned the time %d and the error %v, want 0 and no error", stamp, err)
			}
		})
	}
}

// TestAFullReportOfADeviceThatIsNotHeldIsRefused: Snapshot returns an error for
// a device the bridge does not know, and for an interface that is not in the
// mapping table.
func TestAFullReportOfADeviceThatIsNotHeldIsRefused(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer(printerOne, telemetry()))
	node := newNode()
	made := build(t, fleet, node, fixed(at()))

	if err := made.Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	if _, _, err := made.Snapshot(printerTwo, "Printer1"); err == nil {
		t.Fatal("Snapshot returned no error for a device the bridge does not know")
	}

	if _, _, err := made.Snapshot(printerOne, "Chamber1"); err == nil {
		t.Fatal("Snapshot returned no error for an interface that is not in the mapping table")
	}
}

// TestAPrinterWithAUUIDHasANodeUnderItsIdentifier: the identifier this server
// gives a printer is a UUID, and a UUID is a Node ID as it is. The node of the
// printer is named by it unchanged, and a command for that node reaches the
// printer.
func TestAPrinterWithAUUIDHasANodeUnderItsIdentifier(t *testing.T) {
	t.Parallel()

	const device = "0a29c74c-4984-4515-8267-d12b993a5373"

	fleet := newFleet(printer(device, telemetry()))
	node := newNode()

	if err := build(t, fleet, node, fixed(at())).Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	if got := node.nodes(); !reflect.DeepEqual(got, []string{device}) {
		t.Fatalf("the nodes of the printers are %v, want one named %s", got, device)
	}

	owner := node.ownerOf(t, device, "Printer1", instanceOne)

	if _, err := owner.Invoke(t.Context(), fractalnode.Call{Method: "PauseJob", Caller: "hq"}); err != nil {
		t.Fatalf("pause the print: %v", err)
	}

	if len(fleet.commands) != 1 || fleet.commands[0].device != device {
		t.Fatalf("the command went to %+v, and the printer is %s", fleet.commands, device)
	}
}

// TestOnlyAPrinterHasANode: the core holds devices that are no printers, such
// as a camera. A node of the tree is a printer, so such a device gets none. A
// listing and an event reach a device through the same place, and this test
// goes through a listing.
func TestOnlyAPrinterHasANode(t *testing.T) {
	t.Parallel()

	const (
		machine = "0a29c74c-4984-4515-8267-d12b993a5373"
		camera  = "7f1d2c3b-4a5e-4f60-8a9b-0c1d2e3f4a5b"
	)

	watching := printer(camera, telemetry())
	watching.Kind = "camera"

	fleet := newFleet(printer(machine, telemetry()), watching)
	node := newNode()

	if err := build(t, fleet, node, fixed(at())).Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	if got := node.nodes(); !reflect.DeepEqual(got, []string{machine}) {
		t.Fatalf("the nodes are %v, want the one of the printer %s", got, machine)
	}
}

// TestTwoPrintersHaveTwoNodes: each printer has a node of its own, so both
// have a Printer1 with the instance id 1 and neither reports into the other.
func TestTwoPrintersHaveTwoNodes(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer(printerOne, telemetry()), printer(printerTwo, telemetry()))
	node := newNode()

	if err := build(t, fleet, node, fixed(at())).Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	if got, want := node.nodes(), []string{printerOne, printerTwo}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the nodes of the printers are %v, want %v", got, want)
	}

	for _, device := range []string{printerOne, printerTwo} {
		if _, err := node.ownerOf(t, device, "Printer1", instanceOne).Invoke(
			t.Context(), fractalnode.Call{Method: "PauseJob", Caller: "hq"},
		); err != nil {
			t.Fatalf("pause the print of %s: %v", device, err)
		}
	}

	sent := []string{fleet.commands[0].device, fleet.commands[1].device}
	if want := []string{printerOne, printerTwo}; !reflect.DeepEqual(sent, want) {
		t.Fatalf("the commands went to %v, want %v", sent, want)
	}
}

// TestAPrinterThatIsAwayLeavesItsNode: the bridge stops the node of a printer
// that is offline, or that the host no longer lists, so the servers above mark
// it stale. It sends no report for that printer, and a reading that arrives
// late changes nothing. When the printer returns, its node starts again with
// every interface.
func TestAPrinterThatIsAwayLeavesItsNode(t *testing.T) {
	t.Parallel()

	offline := func(fleet *fakeFleet, made *bridge.Bridge) {
		away := fleet.devices[printerOne]
		away.Connected = false
		fleet.devices[printerOne] = away
		made.Touch(t.Context(), printerOne)
	}
	removed := func(fleet *fakeFleet, made *bridge.Bridge) {
		fleet.remove(printerOne)
		made.Touch(t.Context(), printerOne)
	}
	late := func(made *bridge.Bridge) {
		made.Sample(t.Context(), printerOne, "/state", json.RawMessage(`"READY"`), at().Add(time.Second))
	}

	for name, leave := range map[string]func(*fakeFleet, *bridge.Bridge){
		"offline":          offline,
		"no longer listed": removed,
		"a late reading while offline": func(fleet *fakeFleet, made *bridge.Bridge) {
			offline(fleet, made)
			late(made)
		},
		"a late reading after removal": func(fleet *fakeFleet, made *bridge.Bridge) {
			removed(fleet, made)
			late(made)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fleet := newFleet(printer(printerOne, telemetry()))
			node := newNode()
			made := build(t, fleet, node, fixed(at()))

			if err := made.Sync(t.Context()); err != nil {
				t.Fatalf("read the devices: %v", err)
			}

			made.Flush(t.Context())

			before := len(node.seen())

			leave(fleet, made)
			made.Flush(t.Context())

			type outcome struct {
				Nodes   []string
				Left    []string
				Reports int
			}

			got := outcome{Nodes: node.nodes(), Left: node.left, Reports: len(node.seen()) - before}
			if want := (outcome{Left: []string{printerOne}}); !reflect.DeepEqual(got, want) {
				t.Fatalf("after the printer left: %+v, want %+v", got, want)
			}

			fleet.devices[printerOne] = printer(printerOne, telemetry())
			fleet.order = []string{printerOne}
			made.Touch(t.Context(), printerOne)

			if nodes, instances := node.nodes(), len(node.instances); len(nodes) != 1 || instances != 7 {
				t.Fatalf("after the printer returned its node runs %v with %d instances, want one node with 7",
					nodes, instances)
			}
		})
	}
}

// TestADeviceUUIDIsSixteenBytesInBase64URL: Device1.uuid is the 16 bytes of
// the device's UUID in unpadded base64url (domain-common.md). An identifier
// that is not a UUID gives null.
func TestADeviceUUIDIsSixteenBytesInBase64URL(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		id   string
		want string
	}{
		"a uuid":              {id: "0a29c74c-4984-4515-8267-d12b993a5373", want: `"CinHTEmERRWCZ9ErmTpTcw"`},
		"not a uuid":          {id: printerOne, want: `null`},
		"dashes out of place": {id: "0a29c74c4984-4515-8267-d12b993a-5373", want: `null`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			made := build(t, newFleet(printer(tc.id, telemetry())), newNode(), fixed(at()))
			if err := made.Sync(t.Context()); err != nil {
				t.Fatalf("read the devices: %v", err)
			}

			props, _, err := made.Snapshot(tc.id, "Device1")
			if err != nil {
				t.Fatalf("take a full report: %v", err)
			}

			want := fractal.Props{
				"vendor": json.RawMessage(`"Prusa Research"`), "type": json.RawMessage(`"printer"`),
				"model": json.RawMessage(`"MK4"`), "serialNumber": json.RawMessage(strconv.Quote("SN" + tc.id[:6])),
				"uuid": json.RawMessage(tc.want),
			}
			if !reflect.DeepEqual(props, want) {
				t.Errorf("the device reads %s, want %s", props, want)
			}
		})
	}
}

// counting is a log handler that counts the records with each message.
type counting struct {
	mu   sync.Mutex
	seen map[string]int
}

func (c *counting) Enabled(context.Context, slog.Level) bool { return true }

func (c *counting) Handle(_ context.Context, record slog.Record) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.seen[record.Message]++

	return nil
}

func (c *counting) WithAttrs([]slog.Attr) slog.Handler { return c }

func (c *counting) WithGroup(string) slog.Handler { return c }

// TestAPrinterWhoseNodeCannotStartIsLoggedOnce: the bridge asks for the node
// of a printer again at every listing, so a printer that waits for a join
// token is asked for every half minute. The log says why once, and again when
// the reason changes.
func TestAPrinterWhoseNodeCannotStartIsLoggedOnce(t *testing.T) {
	t.Parallel()

	const line = "the node of a printer could not start, so the printer is not shown to the network"

	log := &counting{seen: map[string]int{}}
	node := newNode()
	node.refuse = errors.New("no join token")

	made, err := bridge.New(bridge.Config{
		Fleet: newFleet(printer(printerOne, telemetry())), Nodes: node, Mapping: mapping(t),
		Now: fixed(at()), Logger: slog.New(log),
	})
	if err != nil {
		t.Fatalf("build the bridge: %v", err)
	}

	var got []int

	for _, reason := range []string{"no join token", "no join token", "no join token", "the server does not listen"} {
		node.mu.Lock()
		node.refuse = errors.New(reason)
		node.mu.Unlock()

		if err = made.Sync(t.Context()); err != nil {
			t.Fatalf("read the devices: %v", err)
		}

		log.mu.Lock()
		got = append(got, log.seen[line])
		log.mu.Unlock()
	}

	if want := []int{1, 1, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after each listing the log has %v such lines, want %v", got, want)
	}
}

// TestAPrinterWhoseNodeWasReplacedIsRegisteredAgain: the node of a printer can
// stop while the printer stays connected, and the bridge is then handed a new
// node at the next listing. Nothing is registered on a new node, so the bridge
// registers every interface again and sends the whole state.
func TestAPrinterWhoseNodeWasReplacedIsRegisteredAgain(t *testing.T) {
	t.Parallel()

	fleet := newFleet(printer(printerOne, telemetry()))
	node := newNode()
	made := build(t, fleet, node, fixed(at()))

	if err := made.Sync(t.Context()); err != nil {
		t.Fatalf("read the devices: %v", err)
	}

	made.Flush(t.Context())

	first := node.seenOf("Printer1", instanceOne)

	node.replace(printerOne)

	if err := made.Sync(t.Context()); err != nil {
		t.Fatalf("read the devices again: %v", err)
	}

	made.Flush(t.Context())

	type outcome struct {
		Instances int
		Reports   int
		Resent    bool
	}

	again := node.seenOf("Printer1", instanceOne)
	got := outcome{Instances: len(node.instances), Reports: len(again)}

	if got.Reports == 2 {
		got.Resent = reflect.DeepEqual(again[1].props, first[0].props)
	}

	if want := (outcome{Instances: 7, Reports: 2, Resent: true}); !reflect.DeepEqual(got, want) {
		t.Fatalf("after the node was replaced: %+v, want %+v", got, want)
	}
}
