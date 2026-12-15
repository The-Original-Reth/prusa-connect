package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/prusa3d/fractal-link/bridge"
	"github.com/prusa3d/fractal-link/natsbind"

	"github.com/prusa3d/prusa-connect/sdk/fractal"
	fractalfiles "github.com/prusa3d/prusa-connect/sdk/fractal/files"
	fractalnode "github.com/prusa3d/prusa-connect/sdk/fractal/node"
	"github.com/prusa3d/prusa-connect/sdk/fractal/shadow"
)

// printersDir is the folder of the module's data directory that holds one
// folder for each printer's node.
const printersDir = "printers"

// ErrNoJoinToken means this server checks a token for every node that joins
// it, and the settings hold none for this printer. The printer has no node
// until an operator writes one.
var ErrNoJoinToken = errors.New(
	"this server checks join tokens and printers.join_credentials holds none for this printer")

// ErrPrinterNodesClosed means Node was called after Close. This module stops
// then, and a node started now would have nobody to stop it.
var ErrPrinterNodesClosed = errors.New("the nodes of the printers are closed")

// approvePoll is how often the module looks for the waiting join request of a
// printer's node on a server that asks a person first.
const approvePoll = 250 * time.Millisecond

// ErrNoWayToTheServer means the node of this server has not started to
// listen, so a printer's node has no address to join it at yet.
var ErrNoWayToTheServer = errors.New("this server does not listen for the nodes of its printers yet")

// printerNodes runs the Fractal node of each printer of this server. A printer
// does not speak Fractal, so this process speaks it for the printer: one full
// node for each, with its own NATS server, key and data directory, joined to
// the node of the server.
type printerNodes struct {
	cfg Config
	// server is the transport of the node of this server, which the nodes of
	// the printers join.
	server *natsbind.Binding
	log    *slog.Logger
	// life ends when Close runs, and with it every node of a printer.
	life context.Context //nolint:containedctx // the lifetime of the nodes, not of one request.
	end  context.CancelFunc

	mu      sync.Mutex
	running map[string]*printerNode
	// known has every printer the bridge asked a node for or gave one back
	// for, so it also has a printer that is away.
	known map[string]struct{}
	// leaving has, for each printer whose node is being stopped, a channel
	// that closes when it has stopped. A new node of that printer waits for
	// it, because both use one folder and one Node ID.
	leaving map[string]chan struct{}
	// closing counts the nodes that are being stopped.
	closing sync.WaitGroup
	// closed is true after Close.
	closed bool
}

// printerNode is the running node of one printer.
type printerNode struct {
	binding *natsbind.Binding
	node    *fractalnode.Node
	stop    context.CancelFunc
	done    sync.WaitGroup
}

// newPrinterNodes returns a printerNodes with no node running. The nodes it
// starts later end when ctx ends or Close runs.
func newPrinterNodes(
	ctx context.Context, cfg Config, server *natsbind.Binding, log *slog.Logger,
) *printerNodes {
	life, end := context.WithCancel(ctx)

	return &printerNodes{
		cfg: cfg, server: server, log: log, life: life, end: end,
		running: make(map[string]*printerNode), known: hadNodes(ctx, cfg.DataDir, log),
		leaving: make(map[string]chan struct{}),
	}
}

// hadNodes returns the printers that had a node before this start, by the
// folders of their nodes. The routes ask Known before the first listing of the
// printers answered, and a printer they do not know gets no check of the
// person.
func hadNodes(ctx context.Context, dataDir string, log *slog.Logger) map[string]struct{} {
	known := make(map[string]struct{})

	// With no folder yet, no printer had a node.
	entries, err := os.ReadDir(filepath.Join(dataDir, printersDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.WarnContext(ctx, "the folders of the printers' nodes could not be read, so a printer is "+
			"known only once it is listed", "error", err.Error())
	}

	for _, entry := range entries {
		if entry.IsDir() {
			known[entry.Name()] = struct{}{}
		}
	}

	return known
}

// Node returns the node of the printer with this identifier, and starts it
// when it does not run. The identifier is the Node ID of the node. While an
// earlier node of that printer is still stopping, Node waits for it.
func (p *printerNodes) Node(ctx context.Context, id string) (bridge.Registrar, error) {
	for {
		node, stopping, err := p.nodeOrWait(ctx, id)
		if stopping == nil {
			return node, err
		}

		select {
		case <-stopping:
		case <-ctx.Done():
			return nil, fmt.Errorf("wait for the earlier node of printer %s to stop: %w", id, ctx.Err())
		}
	}
}

// nodeOrWait returns the node of one printer, or the channel that closes when
// an earlier node of that printer has stopped.
func (p *printerNodes) nodeOrWait(ctx context.Context, id string) (bridge.Registrar, <-chan struct{}, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return nil, nil, ErrPrinterNodesClosed
	}

	p.known[id] = struct{}{}

	if held, ok := p.running[id]; ok {
		return registrar{node: held.node}, nil, nil
	}

	if stopping, ok := p.leaving[id]; ok {
		return nil, stopping, nil
	}

	started, err := p.start(ctx, id)
	if err != nil {
		return nil, nil, fmt.Errorf("start the node of printer %s: %w", id, err)
	}

	p.running[id] = started

	return registrar{node: started.node}, nil, nil
}

// Leave stops the node of one printer. The node of the server then finds the
// connection lost, and the servers above mark the printer stale. Leave does
// not wait for the node to stop, so the caller holds no lock that long.
func (p *printerNodes) Leave(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.known[id] = struct{}{}

	if held, ok := p.running[id]; ok {
		p.retire(id, held)
	}
}

// retire takes one node out of the running ones and stops it on another
// goroutine. The caller holds p.mu.
func (p *printerNodes) retire(id string, node *printerNode) {
	delete(p.running, id)

	stopped := make(chan struct{})
	p.leaving[id] = stopped

	p.closing.Go(func() {
		node.close()

		p.mu.Lock()
		delete(p.leaving, id)
		p.mu.Unlock()

		close(stopped)
	})
}

// giveUp stops a node whose part stopped by itself. A goroutine of that node
// calls it, and stopping a node waits for those goroutines, which is why
// retire stops it on another one.
func (p *printerNodes) giveUp(id string, stopped *printerNode) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.running[id] == stopped {
		p.retire(id, stopped)
	}
}

// Admitted reports whether the node of this server admits the node of this
// printer now.
func (p *printerNodes) Admitted(id string) bool {
	return p.server.Admitted(fractal.NodeID(id))
}

// Known reports whether id names a printer of this server, whether or not its
// node runs now. The routes use it to tell the node of a printer of this
// server from another server that joined it.
func (p *printerNodes) Known(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	_, known := p.known[id]

	return known
}

// Close stops every node and waits for each. No node starts after it.
func (p *printerNodes) Close() {
	p.end()

	p.mu.Lock()
	p.closed = true
	held := p.running
	p.running = make(map[string]*printerNode)
	p.mu.Unlock()

	for _, one := range held {
		one.close()
	}

	p.closing.Wait()
}

// start builds the transport and the node of one printer and runs both.
func (p *printerNodes) start(ctx context.Context, id string) (*printerNode, error) {
	bindingCfg, err := p.cfg.printerBinding(id, p.server.JoinAddress())
	if err != nil {
		return nil, err
	}

	bindingCfg.Logger = p.log.With("printer", id)
	holder := &engine{log: bindingCfg.Logger}

	binding, err := natsbind.New(ctx, bindingCfg, holder)
	if err != nil {
		return nil, fmt.Errorf("build the transport: %w", err)
	}

	// With the file extension the node selects ContentStore1 of every node
	// above it. It reads a file where the node of this server holds it, so it
	// asks nobody for one.
	ancestors, err := shadow.New(p.cfg.ancestorShadow())
	if err == nil {
		var node *fractalnode.Node

		node, err = fractalnode.New(fractalnode.Config{
			Binding:   binding,
			Ancestors: ancestors,
			Executed:  binding,
			Processed: binding,
			Logger:    bindingCfg.Logger,
			Path:      binding.Path(),
		})
		if err == nil {
			return p.run(id, binding, holder, node), nil
		}
	}

	_ = binding.Close() // the start failed, and err says why

	return nil, fmt.Errorf("build the node: %w", err)
}

// run stores the node in the engine and starts the goroutines of the node and
// of its transport.
func (p *printerNodes) run(
	id string, binding *natsbind.Binding, holder *engine, node *fractalnode.Node,
) *printerNode {
	holder.node.Store(node)

	running, stop := context.WithCancel(p.life)
	started := &printerNode{binding: binding, node: node, stop: stop}

	// A node with one part gone reports nothing. So when a part ends and
	// nobody stopped the node, the node is given up, and the next call for
	// this printer starts a new one.
	gone := func(part string, err error) {
		reason := "it returned"
		if err != nil {
			reason = err.Error()
		}

		p.log.ErrorContext(running, "a part of a printer's node stopped, so the node starts again",
			"printer", id, "part", part, "error", reason)
		p.giveUp(id, started)
	}

	// The transport runs until it is stopped, so any return of it counts.
	started.done.Go(func() {
		if err := binding.Run(running); running.Err() == nil {
			gone("the transport", err)
		}
	})

	// Start returns once the node runs, so only its error counts.
	started.done.Go(func() {
		if err := node.Start(running); err != nil && running.Err() == nil {
			gone("the node", err)
		}
	})

	if p.cfg.Accept != nil && p.cfg.Accept.AskFirst {
		started.done.Go(func() { p.approve(running, id, binding) })
	}

	return started
}

// approve approves the waiting join request of one printer's node, on a
// server that asks a person before it admits a node it has not seen. A person
// admitted the printer to this server already. The request is known by the key
// of that node, so another node that asks under its Node ID keeps waiting.
func (p *printerNodes) approve(ctx context.Context, id string, node *natsbind.Binding) {
	ticker := time.NewTicker(approvePoll)
	defer ticker.Stop()

	said := ""

	for node.Path() == "" {
		for _, waiting := range p.server.Status().Nodes {
			if string(waiting.ID) != id || waiting.Admission != natsbind.AdmissionPending ||
				waiting.Identity != node.Identity() {
				continue
			}

			if err := p.server.Approve(ctx, waiting.ID); err != nil {
				// The request is tried again at every poll, so the log says each
				// error once.
				if said != err.Error() {
					said = err.Error()
					p.log.WarnContext(ctx, "the node of a printer of this server could not be approved",
						"printer", id, "error", said)
				}

				continue
			}

			p.log.InfoContext(ctx, "this server approved the node of its own printer", "printer", id)

			return
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// close stops the goroutines of the node, then the node, then its transport.
func (n *printerNode) close() {
	n.stop()
	n.done.Wait()

	_ = n.node.Close()
	_ = n.binding.Close()
}

// printerBinding returns the configuration of the transport of one printer's
// node. The node accepts nobody below it, keeps its data in its own folder,
// and joins the node of this server. listening is the address the client
// listener of this server got, and empty before it listens.
func (c Config) printerBinding(id, listening string) (natsbind.Config, error) {
	parent, err := c.ownJoinAddress(listening)
	if err != nil {
		return natsbind.Config{}, err
	}

	cfg := natsbind.Config{
		NodeID:     fractal.NodeID(id),
		DataDir:    filepath.Join(c.DataDir, printersDir, id),
		ParentAddr: parent,
		// The node runs in the process of the node it joins, so it gains
		// nothing by starting before that node answers. And the address it
		// saved may be dead after a restart of this server.
		SameProcess:      true,
		StreamMaxBytes:   c.StreamMaxBytes,
		MaxPayload:       c.MaxPayload,
		LivenessMultiple: c.LivenessMultiple,
	}

	if err = c.durations(&cfg); err != nil {
		return natsbind.Config{}, err
	}

	// A server that checks tokens checks one for the node of its own printer
	// too, because one verification mode holds for every node that joins a
	// server. The server issues none itself.
	if c.Accept != nil && natsbind.Mode(c.Accept.Verification) == natsbind.ModeJWT {
		token := c.Printers.token(id)
		if token == "" {
			return natsbind.Config{}, fmt.Errorf("%w: %s", ErrNoJoinToken, id)
		}

		cfg.JoinCredential = fractal.JoinCredential(token)
	}

	// A deployment runs the file extension as a whole, so the node of a
	// printer takes the files entry of its grant and checks it as any node
	// does.
	if c.Files != nil {
		cfg.JoinExtensions = []fractal.Identifier{fractalfiles.ExtensionName}
		cfg.CheckExtensions = c.Files.checkGrant
	}

	// The node checks the certificate of this server as any node below does.
	// It serves nobody, so it needs no certificate of its own. A server with
	// no accept block serves no TLS to its printers, so the node asks for none.
	if c.Accept != nil && c.TLS != nil && c.TLS.CertFile != "" {
		cfg.TLS = &natsbind.TLSMaterial{CAFiles: c.TLS.CAFiles}
	}

	return cfg, nil
}

// ownJoinAddress returns the address a printer's node sends its join request
// to. With an accept block it is the advertised host, which the certificate
// names, and the port of the client listener. With none it is listening, the
// loopback address the server got.
func (c Config) ownJoinAddress(listening string) (string, error) {
	if c.Accept == nil {
		if listening == "" {
			return "", ErrNoWayToTheServer
		}

		return listening, nil
	}

	advertised, err := url.Parse(c.Accept.Advertise)
	if err != nil {
		return "", fmt.Errorf("read accept.advertise: %w", err)
	}

	listen := c.Accept.ClientListen
	if listen == "" {
		listen = natsbind.DefaultClientListen
	}

	_, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", fmt.Errorf("read accept.client_listen: %w", err)
	}

	return net.JoinHostPort(advertised.Hostname(), port), nil
}
