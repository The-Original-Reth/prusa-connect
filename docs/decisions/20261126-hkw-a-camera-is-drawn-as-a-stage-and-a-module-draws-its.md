---
title: "ADR-20261126-hkw: a camera is drawn as a stage and a module draws its controls over the picture"
description: "A camera's picture is drawn full width with its controls over it, its settings open in a panel over the picture, a small picture opens into a workspace that fills the window, and the module that offers a camera's type draws its own controls over the picture in the camera-overlay slot."
date: 2026-11-26
status: proposed
supersedes: []
amends: [ADR-20261106-xm4]
tags:
  - adr
  - extensions
  - cameras
---
# ADR-20261126-hkw: a camera is drawn as a stage and a module draws its controls over the picture

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Amends [ADR-20261106-xm4](20261106-xm4-a-printer-page-has-a-cameras-tab-and-a-module-draws-under.md) | Related: [ADR-20261106-km2](20261106-km2-a-module-offers-camera-types-that-the-core-runs-on-its.md)

ADR-20261106-xm4 put a camera's picture on the left of its card and its type,
its controls and the modules' sections beside it. A person watching a print
wants the picture as large as the card allows, and the controls where the
eye already is. The same camera is also drawn small on the Printers page, on
a dashboard and on the Now tab, and there it offered nothing but play.

A module that offers a camera type has controls that belong to the picture:
a snapshot, a speaker, the movement of the camera, and readings such as the
SD card. A section under the card is far from the picture, and the small
pictures have no section at all.

## rules

### the stage

1. A camera is drawn as a stage: the picture full width, with play, full
   screen and the camera's settings over it. This replaces xm4 rule 6. The
   settings open in a panel over the picture, and on a narrow card under it.
2. A small picture, on the Printers page, a dashboard or the Now tab, opens
   into a workspace that fills the window, with the same stage. It also
   links to the camera on its printer's Cameras tab. A small picture is not
   a second live view: the workspace plays the same picture, and only while
   the person plays it (xm4 rule 3).
3. The picture says what is wrong with the camera: that it is not running,
   that its picture or its live view did not load, and what its module
   reports. An error the module reports for a camera that is not running
   replaces the core's own words for it.
4. The Printers page draws every camera of a printer in its camera wall,
   grouped under the printer. The wall may be ordered with the printers that
   have a camera first. The server orders it, as it orders every other field,
   so the order holds over every page.

### the slot

5. `camera-overlay` is a slot on the printer-detail screen, in the area
   `camera-picture`, of the section form. It is handed the camera's name.
6. Only the module that offers the camera's type draws over its picture, as
   only that module draws its live view (ADR-20261106-km2). Two modules over
   one picture would cover each other.
7. The overlay is drawn wherever the stage is: on the Cameras tab, and over a
   small picture and in its workspace. The core tells the overlay which of
   these it is in, and a module draws less over a small picture.
8. The overlay's box lets a click through to the picture. A module's control
   takes the pointer back itself.
9. Through the camera tools the stage provides, a module may put its
   controls into the stage's own row beside play. It may hand the core the
   problems it knows of, and ask the core to move focus back to the stage.
   It reaches no other part of the stage.
10. `camera-section` stays under each camera on the Cameras tab, in flow, as
    xm4 rule 7 says.
11. A camera whose module draws its own settings has no core settings button.
    Its type and its removal stay in the card's header.

## enforcement

`make slots-check` holds the table, the generated files, the reference and the
scaffold template for rule 5. The every-slot test finds the `camera-overlay`
outlet on the Cameras tab. The `CameraStage` tests hold rules 1 to 3. The
`SlotOutlet` test holds the namespace that keeps rule 6. The server's device
filter tests hold the order in rule 4.

## rejected

| option | why not |
|---|---|
| draw `camera-section` over the picture | a section drawn today would land over the picture with no pointer, and a small picture would draw every module's section |
| order the camera wall in the browser | the browser would read the whole fleet, four hundred printers at most, to order one page |
| a settings button of the core and one of the module on the same picture | two buttons that look alike and open different panels |
| the stage's layout written for each module that draws over it | the core would name a module, and a second module would need a second copy |
