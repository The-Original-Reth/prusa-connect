---
title: "ADR-20261123-b7n: The bridge warning needs a veth link"
description: "The bridge warning of ADR-20260916-b3x appears only when the container's one interface is a veth link, so macvlan, ipvlan and host networking on a Linux host do not show it."
date: 2026-11-23
status: accepted
supersedes: []
amends:
  - ADR-20260916-b3x
tags:
  - adr
  - discovery
---
# ADR-20261123-b7n: The bridge warning needs a veth link

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Amends: [ADR-20260916-b3x](20260916-b3x-instances-announce-themselves-on-the-network.md) rule 12

A container with one private address is not always on a bridge. A macvlan or
ipvlan link, or host networking on a Linux host, also gives one private address
and reaches the real network. The warning of rule 12 was wrong there. This
record changes when the warning appears. The first line and the words of the
warning stay as rule 12 has them.

## rules

1. This record replaces the condition in rule 12 of
   [ADR-20260916-b3x](20260916-b3x-instances-announce-themselves-on-the-network.md).
   The process counts as containerised when `/.dockerenv` exists or
   `KUBERNETES_SERVICE_HOST` is set. The line adds the warning when every
   announced address is private, they sit on one interface, and the driver of
   that interface is `veth`.
2. The driver is read with the ethtool `ETHTOOL_GDRVINFO` ioctl. This works on
   Linux only. A failed read counts as not veth, so no warning appears.
3. The words of the warning stay fixed, and a test reads them.

## enforcement

`internal/discovery/addresses_test.go` reads the words of the warning and the
conditions. `internal/discovery/veth_linux_test.go` reads the driver name.

## rejected

| option | why not |
|---|---|
| Warn on any lone private interface | It warns on macvlan, ipvlan and host networking, where the announcement does leave the machine. |
| Edit rule 12 in place | A record that changes an older one names it under `amends:`, and the older record is not edited. |
