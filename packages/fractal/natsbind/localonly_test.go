package natsbind_test

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prusa3d/fractal-link/internal/testport"
)

// TestANodeJoinsANodeOnTheSameMachine checks a node that accepts others on
// this machine alone. It listens on ports the system chooses, a node on the
// same machine sends its join request to JoinAddress, and the grant carries
// the leafnode address the node above got, so the two connect.
func TestANodeJoinsANodeOnTheSameMachine(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	aboveCfg, _ := baseConfig(t, nodeOptions{id: "hq", accepts: true})
	aboveCfg.LocalOnly = true
	aboveCfg.ClientListen, aboveCfg.LeafListen, aboveCfg.AdvertisedLeafRemote = "", "", ""
	above := startNode(ctx, t, aboveCfg)

	belowCfg, _ := baseConfig(t, nodeOptions{id: "printer-1", parent: above.binding.JoinAddress()})
	below := startNode(ctx, t, belowCfg)

	waitUntil(t, "the link to come up", func() bool {
		return len(above.engine.Connected()) == 1 && below.engine.ParentConnections() == 1
	})

	if got := below.binding.Path(); got != "hq/printer-1" {
		t.Errorf("the node below has the path %q, want hq/printer-1", got)
	}
}

// TestANodeThatWaitsForItsJoinFindsAParentThatMoved checks a node with
// SameProcess. The node above comes back later than a node with a saved
// Node Path waits by default, and it listens for its leafnodes on another
// port than before, as a node for this machine alone does after every start.
// The leafnode address the node below saved is then dead. It still connects,
// because it starts only with the address of the new grant.
func TestANodeThatWaitsForItsJoinFindsAParentThatMoved(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	aboveCfg, _ := baseConfig(t, nodeOptions{id: "hq", accepts: true})
	above := startNode(ctx, t, aboveCfg)

	belowCfg, _ := baseConfig(t, nodeOptions{id: "printer-1", parent: aboveCfg.ClientListen})
	belowCfg.SameProcess = true
	below := startNode(ctx, t, belowCfg)

	waitUntil(t, "the link to come up", func() bool {
		return len(above.engine.Connected()) == 1 && below.engine.ParentConnections() == 1
	})

	if err := below.binding.Close(); err != nil {
		t.Fatalf("stop the node below: %v", err)
	}
	if err := above.binding.Close(); err != nil {
		t.Fatalf("stop the node above: %v", err)
	}

	// The node below starts first and finds nobody to ask.
	returned := buildNode(ctx, t, belowCfg)

	go func() { _ = returned.binding.Run(ctx) }()

	// Longer than a node with a saved Node Path waits for its join.
	select {
	case <-time.After(6 * time.Second):
	case <-ctx.Done():
		return
	}

	moved := testport.Free(t)
	aboveCfg.LeafListen = fmt.Sprintf("127.0.0.1:%d", moved)
	aboveCfg.AdvertisedLeafRemote = fmt.Sprintf("nats://127.0.0.1:%d", moved)
	startNode(ctx, t, aboveCfg)

	waitUntil(t, "the node below to connect to the parent that moved", func() bool {
		return returned.engine.ParentConnections() >= 1
	})
}

// tlsWarnings counts the warnings that TLS is off, by the node that wrote
// them.
type tlsWarnings struct {
	mu    sync.Mutex
	count map[string]int
}

func (w *tlsWarnings) handler(node string) slog.Handler { return tlsCounter{all: w, node: node} }

type tlsCounter struct {
	all  *tlsWarnings
	node string
}

func (c tlsCounter) Enabled(context.Context, slog.Level) bool { return true }

func (c tlsCounter) Handle(_ context.Context, record slog.Record) error {
	if strings.HasPrefix(record.Message, "tls is off on this node") {
		c.all.mu.Lock()
		c.all.count[c.node]++
		c.all.mu.Unlock()
	}

	return nil
}

func (c tlsCounter) WithAttrs([]slog.Attr) slog.Handler { return c }

func (c tlsCounter) WithGroup(string) slog.Handler { return c }

// TestANodeInTheProcessOfItsParentDoesNotRepeatTheTLSWarning checks who says
// that TLS is off. A node says it once at its start. A node that runs in the
// process of the node it joins does not: that node said it already, and a
// server with a hundred printers would write it a hundred times more.
func TestANodeInTheProcessOfItsParentDoesNotRepeatTheTLSWarning(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	warned := &tlsWarnings{count: map[string]int{}}

	aboveCfg, _ := baseConfig(t, nodeOptions{id: "hq", accepts: true})
	aboveCfg.Logger = slog.New(warned.handler("hq"))
	startNode(ctx, t, aboveCfg)

	insideCfg, _ := baseConfig(t, nodeOptions{id: "printer-1", parent: aboveCfg.ClientListen})
	insideCfg.SameProcess = true
	insideCfg.Logger = slog.New(warned.handler("printer-1"))
	startNode(ctx, t, insideCfg)

	otherCfg, _ := baseConfig(t, nodeOptions{id: "brno", parent: aboveCfg.ClientListen})
	otherCfg.Logger = slog.New(warned.handler("brno"))
	startNode(ctx, t, otherCfg)

	warned.mu.Lock()
	defer warned.mu.Unlock()

	if want := map[string]int{"hq": 1, "brno": 1}; !reflect.DeepEqual(warned.count, want) {
		t.Fatalf("the warnings that TLS is off are %v, want %v", warned.count, want)
	}
}
