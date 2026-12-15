// The program that shows the page: PrusaSlicer or another app
// (ADR-20261125-x5c).
import { createSlicer } from '@prusa/connect-ui/slicer';
import { describe, expect, it } from 'vitest';

import { hostOf, type HostWindow } from './host';
import {
  type BridgeWindow,
  type SlicerLook,
  startSlicerBridge,
} from './slicer/bridge';

const pageWith = (hosts: Pick<HostWindow, '_prusaApp' | '_prusaSlicer'>) => {
  const target = new EventTarget();
  const page: HostWindow = {
    ...hosts,
    addEventListener: (type, listener) => {
      target.addEventListener(type, listener);
    },
    removeEventListener: (type, listener) => {
      target.removeEventListener(type, listener);
    },
    dispatchEvent: (event) => target.dispatchEvent(event),
  };

  return page;
};

const post = () => undefined;

describe('the host of a page', () => {
  it('is nobody in a plain browser', () => {
    expect(hostOf(pageWith({}))).toBeUndefined();
  });

  it('is the app that put its name on the page', () => {
    const host = hostOf(pageWith({ _prusaApp: { postMessage: post } }));

    expect(host?.name).toBe('app');
  });

  it('sends the app a message as JSON text', () => {
    const sent: unknown[] = [];
    const host = hostOf(
      pageWith({ _prusaApp: { postMessage: (message) => sent.push(message) } }),
    );

    expect(
      host?.post({ action: 'REQUEST_OPEN_IN_BROWSER', url: 'https://x' }),
    ).toBe(true);
    expect(sent).toEqual([
      '{"action":"REQUEST_OPEN_IN_BROWSER","url":"https://x"}',
    ]);
  });

  it('sends PrusaSlicer a message as it was given', () => {
    const sent: unknown[] = [];
    const host = hostOf(
      pageWith({
        _prusaSlicer: { postMessage: (message) => sent.push(message) },
      }),
    );

    host?.post({ action: 'REQUEST_CONFIG' });

    expect(sent).toEqual([{ action: 'REQUEST_CONFIG' }]);
  });

  it('is PrusaSlicer when both names are on the page', () => {
    const host = hostOf(
      pageWith({
        _prusaApp: { postMessage: post },
        _prusaSlicer: { postMessage: post },
      }),
    );

    expect(host?.name).toBe('slicer');
  });
});

describe('a page an app other than PrusaSlicer shows', () => {
  it('is driven with the calls and the messages of PrusaSlicer', () => {
    const sent: unknown[] = [];
    const looks: SlicerLook[] = [];
    const page = pageWith({
      _prusaApp: { postMessage: (message) => sent.push(message) },
    });

    startSlicerBridge({
      page,
      host: hostOf(page),
      slicer: createSlicer(() => page),
      endSession: () => Promise.resolve(),
      reload: () => undefined,
      schedule: () => () => undefined,
      onLook: (look) => looks.push(look),
    });
    const api: BridgeWindow = page;
    api._prusaConnect_v2?.init({ language: 'cs_CZ', colorMode: 'DARK' });

    expect(sent).toEqual(['{"action":"REQUEST_CONFIG"}']);
    expect(looks).toEqual([{ language: 'cs', dark: true }]);
  });

  it('leaves what a module does for PrusaSlicer switched off', () => {
    const page = pageWith({ _prusaApp: { postMessage: post } });

    expect(createSlicer(() => page).available).toBe(false);
  });
});
