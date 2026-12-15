---
title: "ADR-20261116-tv7: a shared file is printed from the list of shared folders"
description: "The list of the folders other servers share has a print button on each print file, which sends PrintFile to the nodes of the printers below this server that can reach the file."
date: 2026-11-16
status: proposed
supersedes: []
amends: [ADR-20261023-7r3]
tags:
  - adr
  - fractal
  - frontend
---
# ADR-20261116-tv7: a shared file is printed from the list of shared folders

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Amends [ADR-20261023-7r3](20261023-7r3-fractal-files-are-shared-folders-fetched-over-https.md) rule 11 | Builds on [ADR-20261113-6t7](20261113-6t7-every-printer-of-a-server-is-a-fractal-node-of-its-own.md) and [ADR-20261119-fet](20261119-fet-a-person-lets-a-module-operate-one-printer-from-the-module.md)

A person at a server sees the folders the other servers share with it. This
record says how that person prints one of those files. The printers are the
nodes of ADR-20261113-6t7, and the print is the `PrintFile` call of
ADR-20261023-7r3 rules 41 to 47.

## rules

1. Each print file in the list of shared folders has a print button. A file
   of a server this server has not heard from has none, because no printer
   can fetch it.
2. The button opens a dialog that lists printers and sends the file to the
   ones a person ticks. It is drawn from the same parts as the print dialog
   of this server's own storage.
3. The dialog lists the printers below this server whose place in the tree
   is under the server that shares the file. A printer obtains a file from
   the servers above it, so no other printer can reach it.
4. A print is one `PrintFile` call on the node of the printer, with the
   `fractal` URL of the file and its name. The dialog sends one call for
   each ticked printer, through the route of the module that sends a method
   call.
5. A printer takes `PrintFile` in the state `READY` alone. The dialog blocks
   every other printer and says why, with one exception in rule 6.
6. A printer of this server is graded by the state the core reports, which
   the core hears before the tree does. One that the core reports as idle is
   offered: the dialog sends `SetReady` to it and then `PrintFile`. A print
   from this server's own storage starts on an idle printer too. A printer of
   another server is never marked ready from here, because nobody at this
   server saw its bed.
7. A printer whose report may be out of date is blocked, with the time of its
   last report. So is a printer of this server that the person on the page
   may not operate.
8. The dialog reads the printers when it opens, when a person presses
   Refresh, and when the answer of a send finds it open. It shows the state
   of a printer of this server in the words of the core, as the print dialog
   of the storage page does. When one printer alone can print, the dialog
   ticks it, unless that printer would be marked ready: marking it says its
   bed is clear, which only the person can know.
9. A refusal is shown above the list, under the name of its printer, and the
   dialog stays open. When every print was sent, the dialog closes. A print
   that was sent is said in a toast. So is a refusal that arrives after a
   person closed the dialog or opened it for another file, and it changes
   nothing in the dialog on screen.
10. A server that runs the file extension keeps `Printer1` and `Device1` of
    every node below it in its descendant shadow, as it keeps `ContentStore1`.
    It does so whatever `shadow.patterns` selects besides. Without them the
    dialog would list no printer until an operator changed the settings.
11. The routes that list the nodes below and their interfaces show a printer
    of this server only to a person who may observe that printer. The node of
    a printer carries its serial number and its state, and rule 10 puts it in
    the copy of every server with the file extension. A printer the host
    cannot answer for is left out, and the log of the module says so.
12. A print on a printer of this server first writes the grant of
    ADR-20261119-fet rule 1 for the link, when the link does not hold it. The
    dialog writes it through the grant routes of the core with the client of
    the person on the page, and sends the print after it. A printer whose
    grant the core refuses gets no print, and the dialog shows the refusal.
13. The dialog does that for a person whose actions on the printer include
    `administer`. It reads the grants of each such printer with the printers:
    when it opens, on Refresh and after a send. It says under the printer that
    the print gives the link the right to operate it, and that the right
    stays. It ticks no such printer for the person. The dialog withdraws no
    grant.

## what follows

- every server with the file extension receives the state of every printer
  below it, also the printers of the servers below
- the dialog shows a printer of another server by its model and serial
  number, because a server does not report the name it gave its printer
- a person who may view the link of a server sees every printer of the
  servers below it, with its serial number and state. This server cannot ask
  whether that person may observe a printer of another server
- a print that fails after `SetReady` leaves the printer ready
- each of the two list routes asks the host once for every printer of this
  server before it cuts a page. The dialog reads the list when it opens, on
  Refresh and after a send. The host has no call that answers for many
  printers at once
- a print on a printer of this server runs as the module, as ADR-20261113-6t7
  rule 16 says. An install gives a module the viewer role and no role above
  it. So an operator grants the link the operator role on each printer
  it may print on. Until then the print is refused with `0x2011`, and the
  dialog says that the link needs the right to operate the printer. Rules
  12 and 13 let a person who administers the printer write that grant with
  the print. This record does not change that rule of the core
- a person who may operate a printer and does not administer it still meets
  that refusal, and an administrator has to print there once or write the
  grant
- no page of the web app shows the grant of the link or withdraws it. The
  access card of a printer lists people. A person withdraws the grant
  through the grant routes of the core
- the grant stays after the print. With `command_principal` set to `self` it
  also lets the servers above command that printer, because their calls run
  as the module then
- each read of the printers asks the core once for each printer the person
  administers. A change of the devices of this server asks nothing
- the dialog names the link `sink:fractal`. A server that installs the
  module under another name gets a grant for a name nothing holds
- the node of a printer takes `PrintFile` only once it heard the printer say
  it is ready, and the core hears that first. So for a printer of this
  server the page asks again for up to two seconds when the print is
  answered as not ready
- the dialog does not show how far a file got on its way to a printer, and
  the page has no list of the prints it sent
- a file this server shares itself is not in this list. It prints from this
  server's own storage page, on this server's printers alone

## enforcement

| rule | gate |
|---|---|
| 1 | `shared-stores.svelte.test.ts` in `frontend/src/lib/fractal/shared-stores` |
| 2 | none. Review holds it |
| 3, 5, 6, 7 | `targets.test.ts` in `frontend/src/lib/fractal/shared-print` |
| 4, 6 | `fractal-printers.svelte.test.ts` in `frontend/src/lib/stores` |
| 5 to 9 | `shared-print-dialog.svelte.test.ts` in `frontend/src/lib/fractal/shared-print` |
| 8, the read at the opening | `shared-stores.svelte.test.ts` in `frontend/src/lib/fractal/shared-stores` |
| 10, the selection | `TestAServerWithFilesKeepsThePrintersBelow` in `packages/fractal` |
| 11 | `TestAPersonListsOnlyThePrintersTheyMayObserve` in `packages/fractal` |
| 12, 13 | `shared-print-dialog.svelte.test.ts` in `frontend/src/lib/fractal/shared-print` |
| 12, the grant it reads and writes | `fractal-printers.svelte.test.ts` in `frontend/src/lib/stores` |

## rejected

| option | why not |
|---|---|
| offer only printers in `READY` | a printer that is on and free reports idle, so the dialog would block most printers of a server |
| a tick box "the bed is clear" for every printer | it lets a person at one server mark the printer of another ready without seeing it |
| leave the shadow to `shadow.patterns` | the button would offer nothing on a server with default settings |
| reuse the print dialog of the storage page | it takes the devices of the core and sends through the core, and a printer of another server is neither |
