// The program that shows the page in its own web view and drives it:
// PrusaSlicer, or another app such as a phone app (ADR-20261125-x5c). Each
// puts an object with `postMessage` on the page under its own name.
import type { SlicerMessage, SlicerWindow } from '@prusa/connect-ui/slicer';

// In the order the page looks for them, so a page inside PrusaSlicer talks to
// the slicer. An app gets a message as JSON text, because the channel of a
// phone web view carries only text.
const HOSTS = [
  { name: 'slicer', key: '_prusaSlicer', text: false },
  { name: 'app', key: '_prusaApp', text: true },
] as const;

interface Channel {
  postMessage?(message: HostMessage | string): void;
}

/** What the page sends: the slicer's messages, and one that only an app gets. */
export type HostMessage =
  | SlicerMessage
  /** The person signed out on the page, so the app does not sign them in again. */
  | { action: 'LOGOUT' };

export interface Host {
  readonly name: (typeof HOSTS)[number]['name'];
  /** Sends the host a message. False when the host has left the page. */
  post(message: HostMessage): boolean;
}

export type HostWindow = SlicerWindow & {
  _prusaApp?: { postMessage?(message: string): void } | undefined;
};

export const hostOf = (page: HostWindow): Host | undefined => {
  for (const { name, key, text } of HOSTS) {
    if (typeof page[key]?.postMessage !== 'function') continue;

    return {
      name,
      post: (message) => {
        const found: Channel | undefined = page[key];
        if (typeof found?.postMessage !== 'function') return false;
        found.postMessage(text ? JSON.stringify(message) : message);

        return true;
      },
    };
  }

  return undefined;
};
