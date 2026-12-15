package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prusa3d/fractal-link/bridge"
	"github.com/prusa3d/fractal-link/internal/testport"
	"github.com/prusa3d/fractal-link/natsbind"

	"github.com/prusa3d/prusa-connect/sdk/deviceapi"
	"github.com/prusa3d/prusa-connect/sdk/fractal"
	fractalnode "github.com/prusa3d/prusa-connect/sdk/fractal/node"
	"github.com/prusa3d/prusa-connect/sdk/fractal/shadow"
)

// printer is the identifier of the printer in these tests, in the form the
// host gives one.
const printer = "5f0c7a2e-6b1d-4c3a-9e8f-2a4b6c8d0e1f"

// ready is an owner whose full state is one property, so a test reads in the
// shadow above what the node of a printer reported.
type ready struct{ quiet }

func (ready) Snapshot(context.Context) (fractal.Props, fractal.Timestamp, error) {
	return fractal.Props{"state": json.RawMessage(`"READY"`)}, 0, nil
}

// TestAPrinterNodeJoinsTheServer: the node of a printer joins the node of its
// server over the real transport, takes the Node Path below it, and its state
// reaches the shadow of the server under that path.
func TestAPrinterNodeJoinsTheServer(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts two NATS servers and joins one to the other")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	record := settingsAbove(t, t.TempDir(), testport.Free(t), testport.Free(t))
	hq := started(ctx, t, record, noMachines{})

	cfg, err := ParseConfig([]byte(record))
	if err != nil {
		t.Fatalf("read the settings: %v", err)
	}

	nodes := newPrinterNodes(ctx, cfg, hq.binding, slog.New(slog.DiscardHandler))
	t.Cleanup(nodes.Close)

	node, err := nodes.Node(ctx, printer)
	if err != nil {
		t.Fatalf("start the node of the printer: %v", err)
	}

	if _, err = node.Register(fractalnode.Instance{
		Owner: ready{}, Name: "Printer1", Instance: "1",
	}); err != nil {
		t.Fatalf("register the printer on its node: %v", err)
	}

	key := shadow.Key{Node: "hq/" + printer, Interface: "Printer1", Instance: "1"}

	got := awaitShadow(t, hq, key).Props
	if want := (map[string]json.RawMessage{"state": json.RawMessage(`"READY"`)}); !reflect.DeepEqual(got, want) {
		t.Fatalf("the shadow of hq has %v for the printer, want %v", got, want)
	}
}

// awaitStatus waits until the shadow of the node above has key with the
// status want.
func awaitStatus(t *testing.T, above *parts, key shadow.Key, want shadow.Status) {
	t.Helper()

	deadline := time.Now().Add(crossWait)
	for time.Now().Before(deadline) {
		for _, held := range above.shadow.Subtree("hq") {
			if held.Node == key.Node && held.Interface == key.Interface &&
				held.Instance == key.Instance && held.Status == want.String() {
				return
			}
		}

		time.Sleep(crossPoll)
	}

	t.Fatalf("the shadow of the node above never had %s with the status %s", key, want)
}

// TestAPrinterThatIsAwayIsStale: when the node of a printer stops, the server
// marks the printer stale. When the node starts again it keeps its Node ID,
// and the printer is current again.
func TestAPrinterThatIsAwayIsStale(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts two NATS servers and joins one to the other")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	record := settingsAbove(t, t.TempDir(), testport.Free(t), testport.Free(t))
	hq := started(ctx, t, record, noMachines{})

	cfg, err := ParseConfig([]byte(record))
	if err != nil {
		t.Fatalf("read the settings: %v", err)
	}

	nodes := newPrinterNodes(ctx, cfg, hq.binding, slog.New(slog.DiscardHandler))
	t.Cleanup(nodes.Close)

	key := shadow.Key{Node: "hq/" + printer, Interface: "Printer1", Instance: "1"}

	for _, round := range []string{"the first start", "the return"} {
		node, startErr := nodes.Node(ctx, printer)
		if startErr != nil {
			t.Fatalf("%s: start the node of the printer: %v", round, startErr)
		}

		if _, startErr = node.Register(fractalnode.Instance{
			Owner: ready{}, Name: "Printer1", Instance: "1",
		}); startErr != nil {
			t.Fatalf("%s: register the printer on its node: %v", round, startErr)
		}

		awaitStatus(t, hq, key, shadow.StatusOK)

		nodes.Leave(printer)

		awaitStatus(t, hq, key, shadow.StatusStale)
	}
}

// TestAServerWithNoAcceptBlockTakesItsPrinters: a server whose settings let no
// other server join it still takes the nodes of its own printers. It listens
// for them on the loopback address, on ports the system chooses. It has no
// address for them before it listens, and it shows them once it does, not at
// the next full listing.
func TestAServerWithNoAcceptBlockTakesItsPrinters(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts two NATS servers and joins one to the other")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	hq := started(ctx, t, fmt.Sprintf(`{
		"node_id": "hq",
		"data_dir": %q,
		"dedup_window": "1m",
		"heartbeat_interval": "100ms",
		"max_heartbeat_interval": "200ms",
		"poll_interval": "50ms",
		"resync_interval": "10m",
		"shadow": {"patterns": ["*"]}
	}`, t.TempDir()), newMachine())

	awaitStatus(t, hq, shadow.Key{Node: "hq/" + machine, Interface: "Printer1", Instance: "1"}, shadow.StatusOK)
}

// TestAServerCommandsItsOwnPrinter: a server calls a method on the node of its
// own printer over the real transport, as it calls any node below it. The
// node of the printer sees that its own server called, and the command runs
// as this module.
func TestAServerCommandsItsOwnPrinter(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts two NATS servers and joins one to the other")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	machines := newMachine()
	hq := started(ctx, t, settingsAbove(t, t.TempDir(), testport.Free(t), testport.Free(t)), machines)

	awaitShadow(t, hq, shadow.Key{Node: "hq/" + machine, Interface: "Printer1", Instance: "1"})

	answer, err := hq.node.Call(ctx, fractalnode.CallRequest{
		Target: "hq/" + machine, Interface: "Printer1", Instance: "1", Method: "PauseJob",
		Expires: fractal.TimestampOf(time.Now().Add(crossWait)),
	})
	if err != nil || answer.Error != nil {
		t.Fatalf("the PauseJob call ended with %v and the answer %+v", err, answer.Error)
	}

	type ran struct{ Verb, Principal string }

	var got []ran
	for _, one := range machines.sent() {
		got = append(got, ran{Verb: one.Verb, Principal: one.Principal})
	}

	if want := []ran{{Verb: "core.command.pause_print"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the printer received %+v, want %+v", got, want)
	}
}

// TestAPrinterNodeSendsTheTokenOfItsSettings: under accept.verification jwt
// the node of a printer joins with the token the settings hold for its Node
// ID, and a printer with no token has no node. Under tofu it needs none.
func TestAPrinterNodeSendsTheTokenOfItsSettings(t *testing.T) {
	t.Parallel()

	const other = "0a29c74c-4984-4515-8267-d12b993a5373"

	settings := func(verification string) Config {
		cfg, err := ParseConfig([]byte(`{
			"node_id": "hq", "data_dir": "/d", "dedup_window": "5m",
			"accept": {"advertise": "nats://hq.example:7422", ` + verification + `},
			"printers": {"join_credentials": {"` + printer + `": "a.signed.token"}}
		}`))
		if err != nil {
			t.Fatalf("read the settings: %v", err)
		}

		return cfg
	}

	type joined struct {
		Credential fractal.JoinCredential
		Refused    bool
	}

	jwt := settings(`"verification": "jwt", "jwks_url": "https://keys.example/jwks.json"`)
	tofu := settings(`"verification": "tofu"`)

	got := map[string]joined{}

	for name, tc := range map[string]struct {
		cfg Config
		id  string
	}{
		"jwt, a printer with a token": {jwt, printer},
		"jwt, a printer with none":    {jwt, other},
		"tofu, a printer with none":   {tofu, other},
	} {
		binding, err := tc.cfg.printerBinding(tc.id, "")
		got[name] = joined{Credential: binding.JoinCredential, Refused: errors.Is(err, ErrNoJoinToken)}

		if err != nil && !errors.Is(err, ErrNoJoinToken) {
			t.Fatalf("%s: %v", name, err)
		}
	}

	want := map[string]joined{
		"jwt, a printer with a token": {Credential: "a.signed.token"},
		"jwt, a printer with none":    {Refused: true},
		"tofu, a printer with none":   {},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the nodes of the printers join as %+v, want %+v", got, want)
	}
}

// askingFirst returns the settings of hq with accept.ask_first on, so a node
// it has not seen waits for a person.
func askingFirst(t *testing.T) string {
	t.Helper()

	client, leaf := testport.Free(t), testport.Free(t)

	return fmt.Sprintf(`{
		"node_id": "hq",
		"data_dir": %q,
		"dedup_window": "1m",
		"heartbeat_interval": "100ms",
		"max_heartbeat_interval": "200ms",
		"poll_interval": "50ms",
		"accept": {
			"advertise": "nats://127.0.0.1:%d",
			"client_listen": "127.0.0.1:%d",
			"leaf_listen": "127.0.0.1:%d",
			"ask_first": true
		},
		"shadow": {"patterns": ["*"]},
		"flush_interval": "50ms"
	}`, t.TempDir(), leaf, client, leaf)
}

// TestAServerThatAsksFirstTakesItsOwnPrinters: with accept.ask_first a node
// this server has not seen waits for a person. The node of a printer of this
// server does not wait, because a person admitted that printer to this server
// already.
func TestAServerThatAsksFirstTakesItsOwnPrinters(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts two NATS servers and joins one to the other")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	hq := started(ctx, t, askingFirst(t), newMachine())

	awaitShadow(t, hq, shadow.Key{Node: "hq/" + machine, Interface: "Printer1", Instance: "1"})
}

// TestAStrangerUnderAPrintersNameStillWaits: the server approves the request
// of its own printer's node, which it knows by its key. Another node that
// asks for the Node ID of a printer first keeps waiting for a person.
func TestAStrangerUnderAPrintersNameStillWaits(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts two NATS servers and joins one to the other")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	record := askingFirst(t)
	hq := started(ctx, t, record, noMachines{})

	cfg, err := ParseConfig([]byte(record))
	if err != nil {
		t.Fatalf("read the settings: %v", err)
	}

	strangerCfg, err := cfg.printerBinding(printer, "")
	if err != nil {
		t.Fatalf("build the settings of the stranger: %v", err)
	}

	strangerCfg.DataDir = t.TempDir()

	stranger, err := natsbind.New(ctx, strangerCfg, &engine{log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("build the stranger: %v", err)
	}

	t.Cleanup(func() { _ = stranger.Close() })

	go func() { _ = stranger.Run(ctx) }()

	waiting := func() bool {
		for _, one := range hq.binding.Status().Nodes {
			if one.ID == printer && one.Admission == natsbind.AdmissionPending {
				return true
			}
		}

		return false
	}
	awaitTrue(t, "the stranger to wait for a person", waiting)

	nodes := newPrinterNodes(ctx, cfg, hq.binding, slog.New(slog.DiscardHandler))
	t.Cleanup(nodes.Close)

	if _, err = nodes.Node(ctx, printer); err != nil {
		t.Fatalf("start the node of the printer: %v", err)
	}

	// The server answers the node of the printer that another key holds its
	// Node ID. From then on the module has seen the waiting request, and it
	// looks at the waiting requests every approvePoll.
	awaitTrue(t, "the server to answer the node of the printer", func() bool {
		nodes.mu.Lock()
		defer nodes.mu.Unlock()

		held, runs := nodes.running[printer]

		return runs && held.binding.Status().Uplink.State == natsbind.UplinkDenied
	})

	time.Sleep(2 * approvePoll)

	if !waiting() || stranger.Path() != "" {
		t.Fatalf("the stranger has the path %q and waits %v, want no path and still waiting",
			stranger.Path(), waiting())
	}
}

// TestAPrinterNodeRunsTheFileExtensionOfItsServer: on a server with a files
// block the node of a printer takes the files entry of the grant and checks
// it, as every node of a deployment that runs the file extension does. On a
// server without one it asks for none.
func TestAPrinterNodeRunsTheFileExtensionOfItsServer(t *testing.T) {
	t.Parallel()

	settings := func(files string) Config {
		cfg, err := ParseConfig([]byte(`{
			"node_id": "hq", "data_dir": "/d", "dedup_window": "5m",
			"accept": {"advertise": "nats://hq.example:7422"}` + files + `
		}`))
		if err != nil {
			t.Fatalf("read the settings: %v", err)
		}

		return cfg
	}

	type extension struct {
		Asked   []fractal.Identifier
		Checked bool
	}

	got := map[string]extension{}

	for name, cfg := range map[string]Config{
		"with files":    settings(`, "files": {"base_url": "https://hq.example:8443"}`),
		"without files": settings(``),
	} {
		binding, err := cfg.printerBinding(printer, "")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		got[name] = extension{Asked: binding.JoinExtensions, Checked: binding.CheckExtensions != nil}
	}

	want := map[string]extension{
		"with files":    {Asked: []fractal.Identifier{"files"}, Checked: true},
		"without files": {},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the nodes of the printers ask for %+v, want %+v", got, want)
	}
}

// TestAPrinterNodeStartsOnlyWithAFreshGrant: the node of a printer waits for
// the answer to its join before it starts. A server with no accept block
// listens on other ports after every start, so the leafnode address a node
// saved before is dead, and a node that started on it would stay cut off
// (natsbind, TestANodeThatWaitsForItsJoinFindsAParentThatMoved).
func TestAPrinterNodeStartsOnlyWithAFreshGrant(t *testing.T) {
	t.Parallel()

	cfg, err := ParseConfig([]byte(`{"node_id": "hq", "data_dir": "/d", "dedup_window": "5m"}`))
	if err != nil {
		t.Fatalf("read the settings: %v", err)
	}

	binding, err := cfg.printerBinding(printer, "127.0.0.1:4222")
	if err != nil {
		t.Fatalf("build the settings of the node: %v", err)
	}

	if !binding.SameProcess {
		t.Fatal("the node of a printer may start on a saved leafnode address, want it to wait for its grant")
	}
}

// TestAPrinterNodeThatStoppedIsStartedAgain: the transport of a printer's node
// can stop while the printer stays connected. Here it cannot make the folder
// of its messages. The node is then no longer the node of that printer, and
// the next call for the printer starts a new one, which joins and reports.
func TestAPrinterNodeThatStoppedIsStartedAgain(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts two NATS servers and joins one to the other")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	record := settingsAbove(t, t.TempDir(), testport.Free(t), testport.Free(t))
	hq := started(ctx, t, record, noMachines{})

	cfg, err := ParseConfig([]byte(record))
	if err != nil {
		t.Fatalf("read the settings: %v", err)
	}

	// A file where the node keeps its waiting messages, so its transport
	// joins and then fails to start.
	folder := filepath.Join(cfg.DataDir, printersDir, printer)
	if err = os.MkdirAll(folder, 0o700); err != nil {
		t.Fatalf("make the folder of the node: %v", err)
	}

	obstacle := filepath.Join(folder, "jetstream")
	if err = os.WriteFile(obstacle, []byte("not a folder"), 0o600); err != nil {
		t.Fatalf("write the obstacle: %v", err)
	}

	nodes := newPrinterNodes(ctx, cfg, hq.binding, slog.New(slog.DiscardHandler))
	t.Cleanup(nodes.Close)

	first, err := nodes.Node(ctx, printer)
	if err != nil {
		t.Fatalf("start the node of the printer: %v", err)
	}

	awaitTrue(t, "the node whose transport stopped to be given up", func() bool {
		nodes.mu.Lock()
		defer nodes.mu.Unlock()

		_, runs := nodes.running[printer]

		return !runs
	})

	if err = os.Remove(obstacle); err != nil {
		t.Fatalf("remove the obstacle: %v", err)
	}

	second, err := nodes.Node(ctx, printer)
	if err != nil {
		t.Fatalf("start the node of the printer again: %v", err)
	}

	if second == first {
		t.Fatal("the printer has the node that stopped, want a new one")
	}

	if _, err = second.Register(fractalnode.Instance{Owner: ready{}, Name: "Printer1", Instance: "1"}); err != nil {
		t.Fatalf("register the printer on its new node: %v", err)
	}

	awaitStatus(t, hq, shadow.Key{Node: "hq/" + printer, Interface: "Printer1", Instance: "1"}, shadow.StatusOK)
}

// startedUntil builds one node from the settings in record and runs it until
// the returned function is called, which also waits for it to stop.
func startedUntil(ctx context.Context, t *testing.T, record string, fleet bridge.Fleet) (*parts, func()) {
	t.Helper()

	cfg, err := ParseConfig([]byte(record))
	if err != nil {
		t.Fatalf("read the settings: %v", err)
	}

	running, cancel := context.WithCancel(ctx)

	built, err := build(running, cfg, newLink(), &tree{}, session{fleet: fleet}, slog.New(slog.DiscardHandler))
	if err != nil {
		cancel()
		t.Fatalf("build the node: %v", err)
	}

	var (
		group sync.WaitGroup
		once  sync.Once
	)

	built.start(running, &group, make(chan error, runners))

	stop := func() {
		once.Do(func() {
			cancel()
			group.Wait()
			built.printers.Close()

			_ = built.node.Close()
			_ = built.binding.Close()
		})
	}
	t.Cleanup(stop)

	return built, stop
}

// TestAServerWithPrintersJoinsNoOtherServer: a printer of a server is a node
// below it. The protocol lets no node that holds a child join a parent other
// than the one that granted its Node Path, and no node granted the path of a
// root. So a server that ran as a root with a printer and is then told to join
// asks the server above nothing, and says why on its link. It stays the root
// it was, so its printers keep their nodes.
func TestAServerWithPrintersJoinsNoOtherServer(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts three NATS servers")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	hqClient := testport.Free(t)
	hq := started(ctx, t, settingsAbove(t, t.TempDir(), hqClient, testport.Free(t)), noMachines{})

	dir, client, leaf := t.TempDir(), testport.Free(t), testport.Free(t)
	settings := func(join string) string {
		return fmt.Sprintf(`{
			"node_id": "brno", "data_dir": %q, "dedup_window": "1m",
			"heartbeat_interval": "100ms", "max_heartbeat_interval": "200ms", "poll_interval": "50ms",
			%s
			"accept": {
				"advertise": "nats://127.0.0.1:%d", "client_listen": "127.0.0.1:%d", "leaf_listen": "127.0.0.1:%d"
			},
			"flush_interval": "50ms"
		}`, dir, join, leaf, client, leaf)
	}

	root, stop := startedUntil(ctx, t, settings(""), newMachine())
	awaitTrue(t, "the node of the printer to join the root", func() bool {
		return connectedBelow(root, machine) == "brno/"+machine
	})
	stop()

	join := fmt.Sprintf(`"join": {"address": "127.0.0.1:%d"},`, hqClient)
	told, _ := startedUntil(ctx, t, settings(join), newMachine())

	awaitTrue(t, "the server to say that it joins nobody", func() bool {
		return told.binding.Status().Uplink.State == natsbind.UplinkDenied
	})
	awaitTrue(t, "the node of the printer to join the server that stayed a root", func() bool {
		return connectedBelow(told, machine) == "brno/"+machine
	})

	type outcome struct {
		Refused bool
		Reason  string
		Path    fractal.NodePath
		AtHQ    int
	}

	uplink := told.binding.Status().Uplink
	got := outcome{
		Refused: uplink.Refused, Reason: uplink.Reason,
		Path: told.binding.Path(), AtHQ: len(hq.binding.Status().Nodes),
	}
	want := outcome{
		Refused: true,
		Reason: "this node refused the grant of the node above: a node that has nodes below it " +
			"must not join under a different node: it holds its node path from no node",
		Path: "brno",
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the server that was told to join ended as\n%+v\nwant\n%+v", got, want)
	}
}

// TestAServerThatLosesItsJoinBlockKeepsItsPrinters: the node of a printer
// refuses a grant of its server that names another Node Path. So a server
// with a printer that joined another server, and whose settings then name no
// server to join, keeps the Node Path it was granted. It opens no connection
// to the server above.
func TestAServerThatLosesItsJoinBlockKeepsItsPrinters(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts three NATS servers")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	hqClient := testport.Free(t)
	hq := started(ctx, t, settingsAbove(t, t.TempDir(), hqClient, testport.Free(t)), noMachines{})

	dir, client, leaf := t.TempDir(), testport.Free(t), testport.Free(t)

	below, stop := startedUntil(ctx, t, settingsBelow(t, dir, client, leaf, hqClient), newMachine())
	awaitTrue(t, "the node of the printer to join the server below hq", func() bool {
		return connectedBelow(below, machine) == "hq/workshop/"+machine
	})
	stop()
	awaitTrue(t, "hq to lose the server below", func() bool {
		return connectedBelow(hq, "workshop") == ""
	})

	alone := strings.Replace(settingsBelow(t, dir, client, leaf, hqClient),
		fmt.Sprintf(`"join": {"address": "127.0.0.1:%d"},`, hqClient), "", 1)
	left, _ := startedUntil(ctx, t, alone, newMachine())

	awaitTrue(t, "the node of the printer to join the server that left hq", func() bool {
		return connectedBelow(left, machine) == "hq/workshop/"+machine
	})

	type outcome struct {
		Path   fractal.NodePath
		Uplink natsbind.UplinkState
		AtHQ   fractal.NodePath
	}

	got := outcome{
		Path: left.binding.Path(), Uplink: left.binding.Status().Uplink.State,
		AtHQ: connectedBelow(hq, "workshop"),
	}
	want := outcome{Path: "hq/workshop", Uplink: natsbind.UplinkNotConfigured}

	if got != want {
		t.Fatalf("the server that left hq ended as\n%+v\nwant\n%+v", got, want)
	}
}

// TestAServerThatLeftWithNoPrinterIsARootForGood: a server that joined another
// with no printer, and is then told to join nobody, is a root. The printers it
// gets afterwards join under its own name, so it has to be that root again
// after every restart, and not the place its former parent once granted.
func TestAServerThatLeftWithNoPrinterIsARootForGood(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts three NATS servers")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	hqClient := testport.Free(t)
	hq := started(ctx, t, settingsAbove(t, t.TempDir(), hqClient, testport.Free(t)), noMachines{})

	dir, client, leaf := t.TempDir(), testport.Free(t), testport.Free(t)

	_, stop := startedUntil(ctx, t, settingsBelow(t, dir, client, leaf, hqClient), noMachines{})
	awaitTrue(t, "the server with no printer to join hq", func() bool {
		return connectedBelow(hq, "workshop") == "hq/workshop"
	})
	stop()

	alone := strings.Replace(settingsBelow(t, dir, client, leaf, hqClient),
		fmt.Sprintf(`"join": {"address": "127.0.0.1:%d"},`, hqClient), "", 1)

	for _, round := range []string{"the first start with a printer", "the start after it"} {
		root, stopRoot := startedUntil(ctx, t, alone, newMachine())
		awaitTrue(t, round+": the node of the printer to join the root", func() bool {
			return connectedBelow(root, machine) == "workshop/"+machine
		})

		if got := root.binding.Path(); got != "workshop" {
			t.Fatalf("%s: the server runs as %s, want the root workshop", round, got)
		}

		stopRoot()
	}
}

// connectedBelow returns the Node Path of the node with this Node ID that is
// connected to server, and nothing when no such node is connected.
func connectedBelow(server *parts, id string) fractal.NodePath {
	for _, node := range server.binding.Status().Nodes {
		if string(node.ID) == id && node.Connected {
			return node.Path
		}
	}

	return ""
}

// busyLater is a host that lists its printers once and is busy at every
// listing after it.
type busyLater struct {
	noMachines

	asked atomic.Int32
}

func (b *busyLater) List(context.Context, deviceapi.ListParams) (deviceapi.Page, error) {
	if b.asked.Add(1) > 1 {
		return deviceapi.Page{}, errors.New("the host is busy")
	}

	return deviceapi.Page{}, nil
}

// TestAFailedListingWhenTheServerListensStopsNothing: the module lists the
// printers once more when its server begins to listen. A host that is busy
// at that moment is asked again at the next resync, so no part stops.
func TestAFailedListingWhenTheServerListensStopsNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts a NATS server")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	cfg, err := ParseConfig(fmt.Appendf(nil,
		`{"node_id":"hq","data_dir":%q,"dedup_window":"1m","resync_interval":"10m"}`, t.TempDir()))
	if err != nil {
		t.Fatalf("read the settings: %v", err)
	}

	host := &busyLater{}

	built, err := build(ctx, cfg, newLink(), &tree{}, session{fleet: host}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("build the node: %v", err)
	}

	var group sync.WaitGroup

	failed := make(chan error, runners)
	built.start(ctx, &group, failed)

	t.Cleanup(func() {
		cancel()
		group.Wait()
		built.printers.Close()

		_ = built.node.Close()
		_ = built.binding.Close()
	})

	awaitTrue(t, "the listing that follows the first one", func() bool { return host.asked.Load() >= 2 })

	select {
	case stopped := <-failed:
		t.Fatalf("a part stopped over one busy answer of the host: %v", stopped)
	case <-time.After(20 * crossPoll):
	}
}

// TestAPrinterIsKnownBeforeItsNodeStarts: the routes ask whether a Node ID
// names a printer of this server before they ask the host about the person.
// After a restart they serve before the first listing of the printers, so a
// printer that had a node before is known from its folder, which stays. A
// folder that cannot be read is said in the log.
func TestAPrinterIsKnownBeforeItsNodeStarts(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "printers", printer), 0o700); err != nil {
		t.Fatalf("make the folder of a printer's node: %v", err)
	}

	cfg, err := ParseConfig(fmt.Appendf(nil, `{"node_id":"hq","data_dir":%q,"dedup_window":"1m"}`, dir))
	if err != nil {
		t.Fatalf("read the settings: %v", err)
	}

	nodes := newPrinterNodes(t.Context(), cfg, nil, slog.New(slog.DiscardHandler))
	t.Cleanup(nodes.Close)

	got := map[string]bool{"had a node": nodes.Known(printer), "never seen": nodes.Known(machine)}
	want := map[string]bool{"had a node": true, "never seen": false}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the printers known at the start are %v, want %v", got, want)
	}
}

// TestAnUnreadableFolderOfThePrintersIsSaid: the printers known at the start
// come from the folders of their nodes. When they cannot be read no printer is
// known until the first listing, so the log says it. A server that never had a
// printer has no such folder, and that is said by nobody.
func TestAnUnreadableFolderOfThePrintersIsSaid(t *testing.T) {
	t.Parallel()

	warned := func(prepare func(dir string)) int {
		dir := t.TempDir()
		prepare(dir)

		cfg, err := ParseConfig(fmt.Appendf(nil, `{"node_id":"hq","data_dir":%q,"dedup_window":"1m"}`, dir))
		if err != nil {
			t.Fatalf("read the settings: %v", err)
		}

		var logged bytes.Buffer

		nodes := newPrinterNodes(t.Context(), cfg, nil, slog.New(slog.NewTextHandler(&logged, nil)))
		t.Cleanup(nodes.Close)

		return strings.Count(logged.String(), "level=WARN")
	}

	got := map[string]int{
		"no folder yet": warned(func(string) {}),
		"a file where the folder belongs": warned(func(dir string) {
			if err := os.WriteFile(filepath.Join(dir, "printers"), nil, 0o600); err != nil {
				t.Fatalf("write the file: %v", err)
			}
		}),
	}
	want := map[string]int{"no folder yet": 0, "a file where the folder belongs": 1}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the warnings written at the start are %v, want %v", got, want)
	}
}

// TestNoPrinterNodeStartsAfterClose: once the nodes of the printers are
// closed, a call for one starts nothing. A node started then would have
// nobody to stop it.
func TestNoPrinterNodeStartsAfterClose(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts a NATS server")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	record := settingsAbove(t, t.TempDir(), testport.Free(t), testport.Free(t))
	hq := started(ctx, t, record, noMachines{})

	cfg, err := ParseConfig([]byte(record))
	if err != nil {
		t.Fatalf("read the settings: %v", err)
	}

	nodes := newPrinterNodes(ctx, cfg, hq.binding, slog.New(slog.DiscardHandler))
	nodes.Close()

	if _, err = nodes.Node(ctx, printer); !errors.Is(err, ErrPrinterNodesClosed) {
		t.Fatalf("Node after Close returned %v, want ErrPrinterNodesClosed", err)
	}

	nodes.mu.Lock()
	defer nodes.mu.Unlock()

	if len(nodes.running) != 0 {
		t.Fatalf("%d nodes run after Close, want none", len(nodes.running))
	}
}

// TestPrinterNodesAreUsedFromManyGoroutines: the bridge asks for the node of
// a printer from its listing and from an event at once, and gives one back
// while the routes ask which printers this server has. The race detector
// reads this test. At the end every printer has its node and the server holds
// the state of each.
func TestPrinterNodesAreUsedFromManyGoroutines(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts five NATS servers")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	record := settingsAbove(t, t.TempDir(), testport.Free(t), testport.Free(t))
	hq := started(ctx, t, record, noMachines{})

	cfg, err := ParseConfig([]byte(record))
	if err != nil {
		t.Fatalf("read the settings: %v", err)
	}

	nodes := newPrinterNodes(ctx, cfg, hq.binding, slog.New(slog.DiscardHandler))
	t.Cleanup(nodes.Close)

	// One node joins first, so the others do not ask a server that does not
	// answer joins yet. A request with no answer is sent again after a wait
	// that doubles, and the test would wait with it.
	first, err := nodes.Node(ctx, printer)
	if err != nil {
		t.Fatalf("start the first node: %v", err)
	}

	if _, err = first.Register(fractalnode.Instance{Owner: ready{}, Name: "Printer1", Instance: "1"}); err != nil {
		t.Fatalf("register the first printer: %v", err)
	}

	awaitStatus(t, hq, shadow.Key{Node: "hq/" + printer, Interface: "Printer1", Instance: "1"}, shadow.StatusOK)

	printers := []string{"printer-a", "printer-b", "printer-c", "printer-d"}

	var work sync.WaitGroup

	for _, id := range printers {
		for range 3 {
			work.Go(func() {
				_, _ = nodes.Node(ctx, id)
				nodes.Known(id)
				nodes.Leave(id)
				_, _ = nodes.Node(ctx, id)
			})
		}
	}

	work.Wait()

	for _, id := range printers {
		node, startErr := nodes.Node(ctx, id)
		if startErr != nil {
			t.Fatalf("start the node of %s: %v", id, startErr)
		}

		handle, registerErr := node.Register(fractalnode.Instance{Owner: ready{}, Name: "Printer1", Instance: "1"})
		if registerErr != nil {
			t.Fatalf("register %s on its node: %v", id, registerErr)
		}

		// The node may have joined and answered the request for its full
		// state before the instance was registered. So the state is reported
		// here, as the bridge does at its next flush.
		key := shadow.Key{Node: fractal.NodePath("hq/" + id), Interface: "Printer1", Instance: "1"}
		awaitTrue(t, "the state of "+id+" at the server", func() bool {
			_ = handle.Report(ctx, fractal.Props{"state": json.RawMessage(`"READY"`)}, fractal.TimestampOf(time.Now()))

			for _, held := range hq.shadow.Subtree(key.Node) {
				if held.Interface == key.Interface && held.Status == shadow.StatusOK.String() {
					return true
				}
			}

			return false
		})
	}
}
