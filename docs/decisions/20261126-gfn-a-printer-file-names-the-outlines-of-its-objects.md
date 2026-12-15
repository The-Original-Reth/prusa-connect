---
title: "ADR-20261126-gfn: a printer file names the outlines of its objects"
description: "A driver passes on the objects_info a printer reads out of one print file, the host parses it, and the answer about that file on the device files route carries the outline of each object."
date: 2026-11-26
status: proposed
supersedes: []
amends: []
tags:
  - adr
  - connectors
  - sdk
---
# ADR-20261126-gfn: a printer file names the outlines of its objects

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Builds on [ADR-20261021-ktp](20261021-ktp-a-print-says-which-objects-it-skipped.md)

ADR-20261021-ktp gives a reader the ids of the objects a print can cancel,
and Buddy firmware sends no names and no outlines with them. A page that
draws the objects on the bed needs the outline of each. The slicer writes
them in the file as `objects_info`, and the core could read them only from a
copy of the file on one of its own storages. A print started from a USB
stick had no such copy.

Buddy firmware passes every slicer header it does not know on in the
`FILE_INFO` answer about one file, as text (Prusa-Firmware-Buddy,
`src/connect/render.cpp`, `meta_filter`). `objects_info` is such a header.

## rules

1. `connectorapi.File.ObjectsInfo` holds the `objects_info` value as the
   device sent it. A driver fills it only on `Listing.Directory`, when the
   listing is of one file, as it fills `Preview`.
2. The xBuddy driver takes the value as text or as a JSON object.
3. The host bounds and parses the value as it does a stored file's: nothing
   longer than 16 KiB is read (ADR-20260829-jdq rule 1). A value it cannot
   read gives no objects and never fails the listing.
4. `DeviceFile.objects` on `GET /api/v1/devices/{device_id}/files` carries
   the objects, with the same shape and ids as `PrintDetails.objects`. The id
   is the one the cancel verbs take.

## enforcement

| rule | gate | state |
|---|---|---|
| 1, 2 | `internal/connector/xbuddy/files_internal_test.go`: text, object, absent, wrong type | exists |
| 3 | `internal/printfile/printfile_test.go`: a value longer than 16 KiB gives no objects | exists |
| 3, 4 | `internal/app/devicefiles_test.go`: the simulated printer's file answers its objects, and a folder's entries carry none | exists |
| 4 | `make api-check` against the committed OpenAPI document | exists |

## rejected

| option | why not |
|---|---|
| parse `objects_info` in the driver and add an outline type to `sdk/` | every driver would parse it, and the host already holds a parser and its bounds |
| read the outlines only from the copy on a server storage | a print started from a USB stick, or sent without keeping a copy, has none |
| download the file from the printer to read it | a print file is megabytes, and the printer already reads the header for us |
