---
title: "ADR-20261130-cxw: only an organization administrator installs a module"
description: "Installing or updating a module over the API takes the admin role on the organization, because a module runs as the server. Configuring a resource kind is not enough."
date: 2026-11-30
status: accepted
supersedes: []
amends: [ADR-20261005-64j]
tags:
  - adr
  - modules
  - api
---
# ADR-20261130-cxw: only an organization administrator installs a module

- status: accepted
- date: 2026-11-30

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Amends: [ADR-20261005-64j](20261005-64j-a-deployment-may-read-a-module-catalogue-from-a-marketplace.md) rule 1a

A module is native code with no sandbox. Its process runs as the server's own
user and can read and write everything the server can, the authorization graph
included. Whoever installs a module therefore holds every permission the
server holds.

`POST /api/v1/modules` asked only for configure_resource on the kind the
manifest declares. The manifest is written by the module's author, so a
person who manages one kind could install a release declared under that kind.
Its code then runs as the server, which is more than the grant on one kind
was meant to give.

## rules

1. `POST /api/v1/modules` takes the admin role on the organization. It still
   takes configure_resource on the kind the manifest declares.
2. The rule covers every install the route makes: a new module, an update of
   an installed one, a rollback, and each dependency the install adds. It
   covers the same release installed again too, to approve it or to save
   its ports.
3. The check runs before the server fetches or unpacks anything. The HTTP
   handler asks it first, and the installer asks it again, so a caller that
   reaches the installer another way meets it too.
4. `POST /api/v1/modules/plan` takes the same role, because a plan only feeds
   an install.
5. Switching an approved module on or off, changing its settings, and
   removing a module keep configure_resource on its kind. None of them runs
   code an administrator did not approve.
5a. Switching on a module installed without approval takes the admin role on
   the organization, because its code then runs although nobody approved it.
   The store decides it from the stored declaration, which a request cannot
   change, and refuses when it names no organization. The rule guards the
   switch. A module switched on or approved before it keeps running and is
   not judged again.
6. `module add` on the command line is unchanged. It runs on the machine as
   the operator, who already holds what the server holds.

## enforcement

| rule | gate |
|---|---|
| 1, 3 | `TestOnlyAnOrganizationAdminInstallsAModule` in `internal/transport/http/httpapi/moduleinstall_test.go` |
| 1, a caller who configures no kind | `TestACallerWhoAdministersNoKindStagesNothing`, same file |
| 1, 3, in the installer over the real graph | `TestAKindManagerInstallsNoModule` in `internal/app/moduleinstallgrants_test.go` |
| 1, the role held through a group | `TestAnOrganizationAdminThroughAGroupInstalls`, same file |
| 3, an installer with no graph refuses | `TestAnInstallerWithNoGraphInstallsNothing`, same file |
| 1, an administrator who may not configure the declared kind | `TestACallerTheGraphRefusesWritesNothing` in `internal/app/moduleinstall_test.go` |
| 5a | `TestAKindManagerCannotSwitchOnAModuleNobodyApproved` in `internal/app/resource/switchon_test.go` |
| 5a, the role held through a group | `TestAnOrganizationAdminThroughAGroupSwitchesOnAModuleNobodyApproved`, same file |
| 5, an approved module | `TestAKindManagerSwitchesOnAnApprovedModule`, same file |
| 5a, a store with no organization | `TestAStoreWithNoOrganizationSwitchesOnNoModuleNobodyApproved`, same file |
| 5a, a module already switched on keeps its settings writable | `TestAKindManagerKeepsAModuleAlreadySwitchedOn`, same file |
| 5a, a graph that cannot answer | `TestAGraphThatCannotAnswerSwitchesOnNoModuleNobodyApproved`, same file |
| 4 | `TestOnlyAnOrganizationAdminPlansAnInstall` in `internal/transport/http/httpapi/moduleinstall_test.go` |

## rejected

| option | why not |
|---|---|
| configure_resource on the kind the manifest declares | the author of the module picks the kind, so the grant on one kind would let any code run as the server |
| let a kind manager update from the marketplace only | an update is new code no administrator saw, and it may ask for new grants |
| a new permission for installing modules | it would give the same power as the admin role under a second name |
| run modules in a sandbox, then keep configure_resource | the core has no sandbox, and a module needs the network, files and its own database |
