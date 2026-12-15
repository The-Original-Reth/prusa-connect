---
title: "ADR-20261125-x5c: an app that shows the page drives it as PrusaSlicer does"
description: "The page takes its language, its theme and its page session from any app that puts window._prusaApp on it, with the calls and the messages PrusaSlicer already uses."
date: 2026-11-25
status: proposed
supersedes: []
amends: [ADR-20261112-2eb]
tags:
  - adr
  - auth
  - frontend
---
# ADR-20261125-x5c: an app that shows the page drives it as PrusaSlicer does

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Builds on [ADR-20261112-2eb](20261112-2eb-prusaslicer-3-reaches-this-server-through-a-compatibility.md), [ADR-20261112-nay](20261112-nay-an-app-pairing-credential-also-travels-in-a-jwt-shape.md)

A phone app can show this server's web app in a web view. Such an app has its
own language and its own light or dark theme, and it signs in through the app
pairing. PrusaSlicer already sets all three through `window._prusaSlicer`
([ADR-20261112-2eb](20261112-2eb-prusaslicer-3-reaches-this-server-through-a-compatibility.md)
rule 4).

An app that put `window._prusaSlicer` on the page would get them too. It would
also get what a module draws only for PrusaSlicer, such as the button that
sets the slicer's current printer. So every other app gets a name of its own
and the same calls. PrusaSlicer changes nothing.

## rules

### the name an app uses

1. An app other than PrusaSlicer puts `window._prusaApp.postMessage`
   on the page before the page's scripts run. The frontend checks for it when
   it starts, as it checks for `window._prusaSlicer`.
2. When both names are on the page, the page talks to `window._prusaSlicer`.
   `frontend/src/lib/host.ts` lists the names in the order the page looks
   for them, and one more app is one more line there.
3. With either name the page installs `window._prusaConnect_v1` and
   `window._prusaConnect_v2`, and asks the app for its configuration. The
   calls, their arguments and the messages are the same for both names,
   except `LOGOUT` in rule 9. This rule amends ADR-20261112-2eb rule 4.
4. `window._prusaApp.postMessage` gets each message as JSON text, such as
   `{"action":"REQUEST_CONFIG"}`. The channel of a phone web view carries
   only text: on Android it takes a string, and on iOS an object arrives as
   `[object Object]`. `window._prusaSlicer.postMessage` gets the object, as
   before.

### what the app gets

5. `init` takes `language` and `colorMode`. The page shows that language and
   that theme, whatever this browser remembers. `language` is a tag such as
   `cs` or `cs_CZ`, and `colorMode` is `LIGHT` or `DARK`.
6. The app opens the page session and sets its cookie itself, as
   ADR-20261112-nay rules 6 to 16 say for the slicer. The page sends
   `REQUEST_CONFIG` to ask for a new one. It never receives the app's
   credential.
7. While nobody is signed in, the page waits for the app and shows no sign-in
   form. The text names PrusaSlicer inside PrusaSlicer, and "the app" inside
   any other app.
8. A link that opens a new window is sent to the app as
   `REQUEST_OPEN_IN_BROWSER`.
9. When the person signs out on the page, the page ends its page session and
   then sends the app `LOGOUT`. The app opens no new page session until the
   person signs in again in the app. Without the message the app would answer
   the next `REQUEST_CONFIG` and sign the person in again. PrusaSlicer gets no
   such message.

### what stays the slicer's

10. `slicer.available` in `@prusa/connect-ui/slicer` is true only when
   `window._prusaSlicer` is on the page. What a module draws for PrusaSlicer
   is not drawn inside another app.
11. The names, the calls and the messages PrusaSlicer uses do not change.

## enforcement

| rule | gate |
|---|---|
| 1, 2, 3, 4, 5, 10 | `frontend/src/lib/host.test.ts` |
| 6, 8, 11 | `frontend/src/lib/slicer/bridge.svelte.test.ts`. The slicer and the app start one bridge, so its cases cover both |
| 7, 9 | `frontend/src/app-slicer.svelte.test.ts` |

## rejected

| option | why not |
|---|---|
| the app puts `window._prusaSlicer` on the page | a module then draws its slicer parts in the app, and a change made for the slicer changes the app |
| the language and the theme in the page address | a second way to set what `init` sets, and it gives the page no session |
| a `window._prusaConnect_v3` with calls of its own for other apps | two protocols for one job, and the slicer and an app author each read a different one |
| the app gets each message as an object, as the slicer does | the app has to wrap `postMessage` to turn the object into text, and one that forgets gets `[object Object]` on iOS |
| no sign-out on the page inside an app | a person looks for the sign-out where the web app has it, and the app would need one of its own first |
| a neutral word in place of `slicer` in the helper and its events | module pages import `slicer` and listen for `slicerinit`. A rename breaks them and changes no behaviour |
