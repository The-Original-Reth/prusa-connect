---
title: "ADR-20261113-6t7: every printer of a server is a Fractal node of its own"
description: "The Fractal module runs one leaf node for each printer of this server, joined below the server's node, with one Printer1 and one Device1, and it stops that node while the printer is away."
date: 2026-11-13
status: proposed
supersedes: []
amends: [ADR-20261029-wtt, ADR-20260921-wkf, ADR-20261020-tca, ADR-20261023-7r3]
tags:
  - adr
  - fractal
  - federation
---
# ADR-20261113-6t7: every printer of a server is a Fractal node of its own

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Amends [ADR-20261029-wtt](20261029-wtt-the-fractal-bridge-maps-a-printer-onto-the-vocabulary-by.md) rules 1, 4, 10, 11, 12 and 15, [ADR-20260921-wkf](20260921-wkf-fractal-is-a-module-and-the-protocol-is-in-the-sdk.md) rules 7, 13, 16, 17 and 19, [ADR-20261020-tca](20261020-tca-a-fractal-node-keeps-a-shadow-of-the-nodes-above-it.md) rule 20, [ADR-20261023-7r3](20261023-7r3-fractal-files-are-shared-folders-fetched-over-https.md) rules 41 and 42

A printer of this server does not speak Fractal. The module speaks it for the
printer: it runs one Fractal node for each printer, below the node of the
server. A server above then sees `hq/brno/<printer>` as a node, as the Fractal
specification of 2026-11-13 describes a printer.

One node for the server, with every printer registered on it as interface
instances, is the shape ADR-20261029-wtt describes. Three texts of the
specification do not allow that shape:

- `fractal-requirements.md` says the leaf nodes of the tree are the field
  devices, such as 3D printers, and the nodes above them are controllers
- `domain-3d-print.md` says every printer node MUST expose exactly one
  instance of `Printer1`
- `domain-common.md` says every leaf node MUST expose exactly one instance of
  `Device1`

That shape also has two effects a person can see. A printer that goes away
cannot be marked stale, because only a node can be. And a server cannot print a
shared file on its own printer, because a method call runs downward only and no
node is below itself.

## rules

### the node of a printer

1. The module runs one Fractal node for each printer of this server that it
   may read. The rule for what it may read does not change: the grant on
   `sink:fractal` decides. A device of another kind, such as a camera, has no
   node.
2. The node of a printer is a full node of `fractal-nats.md`. It has its own
   embedded NATS server with JetStream, its own authentication identity and
   its own data directory. It joins the node of the server through the join
   exchange and connects to it as a leafnode. Nothing between the two nodes
   takes a shorter way because they share a process. The one thing the node
   does not fetch is a file, which it reads in place as rule 19 says.
3. The Node ID of a printer is the identifier this server gave the printer.
   That identifier is a UUID in lowercase with hyphens. It meets the Node ID
   rule of `fractal.md` as it is, so the module does not change it.
4. The data of a printer's node is in `printers/<Node ID>/` of the module's
   data directory. The key of the node is there and never leaves it.
5. The node of a printer accepts no node below it. It serves no join endpoint.
6. The module with no printer runs the node of the server and nothing more.
   A server with the module turned off runs no node at all.

### what a printer's node exposes

7. A printer's node exposes exactly one instance of `Device1`, of
   `UpgradableDevice1`, of `Printer1` and of `FDMPrinter1`. The instance id of
   each is `1`. `PrintJob1` and `FDMPrintJob1` have the instance id `1` too.
8. Head `n`, counted from 0, is `FDMPrinterHead1` with the instance id `n+1`.
   Slot `k` of the feeder, counted from 0, is `FilamentSlot1` with the instance
   id `k+1`.
9. The node of the server exposes no interface of a printer. It keeps
   `ContentStore1` for its storages.

### a printer that is away

10. The module stops the node of a printer that the host reports as offline or
    no longer lists. The node of the server then finds the connection lost and
    sends `LOS`, and the servers above mark that printer `STALE`. No property
    of the printer changes for that reason.
11. When the printer returns, the module starts its node again. The node joins
    with the key it has, so it keeps its Node ID, and it sends its full state.
12. A printer that the host removed keeps its admission at the node of the
    server. `fractal.md` does not let a parent release a Node ID because the
    child disconnected.

### the server accepts its printers

13. A server with the module accepts nodes below it, because its printers join
    it. A server whose settings have no `accept` block listens for them on the
    loopback address alone, on ports the system chooses.
14. The join exchange of a printer's node is the same as that of any node. The
    verification mode of `accept` applies to it. With `tofu` a printer's node
    joins with no credential. With `jwt` it sends the token that
    `printers.join_credentials` holds for its Node ID, which the authority
    issued. A printer with no token there has no node, and the module logs
    which printer waits for one. The server issues no token itself.
    `accept.ask_first` is a setting of this module and not of the
    specification. With it on, the module approves the node of a printer of
    this server itself, because a person admitted that printer to this server
    already. It approves the request it knows by the key of that
    node, so another node that asks under the Node ID of a printer waits for
    a person.

### who a command runs as

15. A call that came from a node above this server runs as
    `node:<Node ID of the server directly above this one>`. This server's own
    node is never the principal.
16. A Fractal call names the node that sent it and no person, so the node of a
    printer decides by that node alone. A call the node of this server sent
    runs as this module, the principal `sink:<instance>`. No value passes
    from the route to the node of the printer beside the call itself.
17. Before this server sends a call to the node of one of its own printers for
    a person, the route asks the host whether that person may `operate` the
    printer. It answers `CALL_DENIED` when the person may not. `fractal.md`
    leaves to a node whom it lets send a call, so this rule is the host's own.
    A node below that is not a printer of this server decides for itself.
    The route knows a printer of this server from the folder of its node,
    so the check holds from the first request after a restart.

### files

18. A printer's node runs the file extension when the server does. It reads
    the `files` entry of the grant the server gave it. It selects
    `ContentStore1` of every node above it in its ancestor shadow.
19. `PrintFile` with a `fractal` URL is answered by the printer's node. The
    node reads the object in the place where the node of the server holds it,
    as `fractal-files.md` allows under Reading in Place. The core prints from
    that place, so no byte of the file is copied for the print.
20. Where the node of the server holds no copy, it obtains the object from the
    node above it into its downward cache, as ADR-20261023-7r3 rule 43 says.
    The printer's node then reads that copy in place.
21. A printer's node reads in place only what the node of the server would
    serve it: an object the server publishes, or a copy it keeps. It reads
    nothing once the server revoked its admission. It keeps nothing of what it
    read and has no downward cache.

### what a server with printers must and must not do

22. A server with a printer holds a node below it. `fractal.md` lets no such
    node join a parent other than the one that granted its Node Path. No node
    granted the path of a server with no server above it. So such a server
    sends no join request when it gets a `join` block. Its link says why, and
    it joins after an operator deletes the data directory of the module. Until
    then it stays the root it was, and the nodes of its printers stay below it.
    The node of a printer refuses a grant of its server that names another
    Node Path. So a server with a printer that loses its `join` block keeps
    the Node Path it was granted, and opens no connection to the server above.
    A server with no printer that loses its `join` block is a root, and
    forgets the place it was granted. The printers it gets later then stay
    under its own name after a restart.
23. The node of a printer starts only after its server answered its join
    request. A server with no `accept` block listens on another port after
    every start, so the address the node saved is dead by then.
24. A node of a printer whose transport stopped by itself is given up, and the
    next listing of the printers starts a new one. The bridge registers the
    interfaces of the printer again on the new node.
25. The folder of a printer's node stays when the host removes the printer.
    The key in it holds the Node ID at the server, so a printer that returns
    under the same identifier joins with it.

## what follows

- a server with a hundred printers runs a hundred and one NATS servers in one
  process. Each printer costs memory, goroutines and open files
- the default memory budget of a module is 128 MiB. An operator with many
  printers sets `memory_mib`, and raises the limit of open files
- the server sets `stream_max_bytes` of free disk aside for every node below
  it, so the free disk bounds the number of printers. The default is 32 MiB
  for that reason
- a Raspberry Pi is for a small number of printers. Many tens of printers need
  a larger machine
- a server with a printer holds a child. `fractal.md` forbids a node that
  holds a child to join another parent, so such a server cannot move in the
  tree. A server that ran with no server above it cannot join one later
  either, because no node granted its path. It asks nobody and says so on its
  link, until an operator deletes the data directory of the module
- ADR-20260925-jne, which is proposed and not built, lets a person make
  another member the top of a fleet, and lets a printer with no fleet join
  one later. A member that holds a node below it can do neither under rule
  22. That record has to settle this before it is built
- every printer joins again when the module starts. A server with no `accept`
  block takes its printers at once. A
  server with an `accept` block takes `accept.joins_per_second` requests each
  second, its own printers among them. One that is refused over that rate
  waits before it asks again, so many printers take long with the default
  of 4
- a server reaches its own printers at the address it advertises, as any node
  below does. Where that address does not lead back to the server from the
  server's own machine, it shows no printer
- a program on the machine of a server with no `accept` block can join that
  server as a node, because the mode of that listener is `tofu`
- every printer shows in the list of nodes of the link, and each time a
  printer goes away the host publishes `link.node.lost`
- the address of a printer changes for every caller: the target is
  `<server path>/<printer>`, and the instance is `1`

## enforcement

| rule | gate |
|---|---|
| 1, 4, 5, 6, 12, 25 | none. Review holds them |
| 1, a device that is no printer | `TestOnlyAPrinterHasANode` in `packages/fractal/bridge` |
| 2, 3 | `TestAPrinterNodeJoinsTheServer` in `packages/fractal` |
| 3 | `TestAPrinterWithAUUIDHasANodeUnderItsIdentifier` in `packages/fractal/bridge` |
| 7, 9 | `TestAPrinterNodeHasOnePrinter` and `TestTwoPrintersHaveTwoNodes` in `packages/fractal/bridge` |
| 7, 8 | `TestAnInstanceIsNumberedOnItsNode` in `packages/fractal/bridge` |
| 8 | `TestEveryHeadIsAnInstance` and `TestEverySlotIsAnInstance` in `packages/fractal/bridge` |
| 10, 11 | `TestAPrinterThatIsAwayLeavesItsNode` in `packages/fractal/bridge` |
| 10, 11 | `TestAPrinterThatIsAwayIsStale` in `packages/fractal` |
| 13 | `TestAServerWithNoAcceptBlockTakesItsPrinters` in `packages/fractal` |
| what follows, the free disk | `TestTheFreeDiskBoundsHowManyNodesJoin` in `packages/fractal/natsbind` |
| 14 | `TestAServerThatChecksTokensTakesThePrinterWithOne` in `packages/fractal` |
| 22 | `TestAServerWithPrintersJoinsNoOtherServer` in `packages/fractal` |
| 22 | `TestARootWithChildrenAsksNobody` in `sdk/fractal/join` |
| 22 | `TestAServerThatLosesItsJoinBlockKeepsItsPrinters` in `packages/fractal` |
| 22 | `TestAServerThatLeftWithNoPrinterIsARootForGood` in `packages/fractal` |
| 17, after a restart | `TestAPrinterIsKnownBeforeItsNodeStarts` in `packages/fractal` |
| 23 | `TestANodeThatWaitsForItsJoinFindsAParentThatMoved` in `packages/fractal/natsbind` |
| 23 | `TestAPrinterNodeStartsOnlyWithAFreshGrant` in `packages/fractal` |
| 24 | `TestAPrinterNodeThatStoppedIsStartedAgain` in `packages/fractal` |
| 24 | `TestAPrinterWhoseNodeWasReplacedIsRegisteredAgain` in `packages/fractal/bridge` |
| 14 | `TestAPrinterNodeSendsTheTokenOfItsSettings` in `packages/fractal` |
| 14 | `TestAServerThatAsksFirstTakesItsOwnPrinters` and `TestAStrangerUnderAPrintersNameStillWaits` in `packages/fractal` |
| 15, 16 | `TestWhoACommandRunsAs` and `TestACommandRunsAsWhoeverTheCallerIs` in `packages/fractal` and its `bridge` |
| 15 | `TestTwoServersOneUnderTheOther` in `packages/fractal` |
| 16 | `TestAServerCommandsItsOwnPrinter` in `packages/fractal` |
| 17 | `TestOnlyAPersonWhoMayOperateAPrinterCallsIt` in `packages/fractal` |
| 18 | `TestAPrinterNodeRunsTheFileExtensionOfItsServer` in `packages/fractal` |
| 18, 19, 20, 21 | `TestAServerPrintsASharedFileOnItsOwnPrinter` in `packages/fractal` |
| 19, 20 | `TestThreeServersPrintASharedFile` in `packages/fractal` |
| 21 | `TestPrintFileEnds` in `packages/fractal/bridge`, the case of a revoked node |

## rejected

| option | why not |
|---|---|
| keep the printers as instances on the node of the server | `domain-3d-print.md` and `domain-common.md` ask for exactly one `Printer1` and one `Device1` on a node |
| a link inside the process between the two nodes, with no NATS server | `fractal-nats.md` asks every node for its own NATS server and a leafnode connection |
| write the admission of a printer's node without a join request | `fractal.md` says a parent admits a child by granting its join request |
| the server issues the tokens of its own printers | under `jwt` the authority decides which node joins. A server that signs for its printers decides in its place |
| `tofu` for the printers of a server whose mode is `jwt` | `fractal-nats.md` gives a parent one mode for every node that joins it |
| fetch the file with `Get` from the server on the same host | it writes a second copy of a large file beside the first. `fractal-files.md` lets the node read it in place |
| a route of the module that prints a shared file on a printer of this server | the specification has no call from a node to itself, and a printer's node makes that route needless |
| run a call a person started as that person at the node of the printer | the person would have to pass from one node to the other beside the call |
| keep the node of a printer that is away, with `BLOCKED` as its state | the servers above read a state the printer does not have. The protocol offers `STALE` for it |
