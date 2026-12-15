import { flushSync } from 'svelte';
import { describe, expect, it } from 'vitest';

import { bind } from 'fractal-client';

import { json, problem, type Routes, stubClient } from '../../test/stub';
import {
  CallRefused,
  fractalUrlOf,
  FractalPrinters,
} from './fractal-printers.svelte';

const MOUNT = '/api/v1/modules/com.github.aux.prusa3d.fractal-link';
const BELOW = `GET ${MOUNT}/nodes/hq/brno`;
const ONE = 'hq/brno/0190a1b2';
const TWO = 'hq/brno/zabovresky/0190c3d4';

const of = (
  node: string,
  name: string,
  props: Record<string, unknown>,
  status: 'OK' | 'STALE' = 'OK',
) => ({
  node,
  interface: name,
  instance: '1',
  status,
  updated_at: 1_793_700_000_000,
  props,
});

const page = (items: unknown[], next?: string) =>
  json(200, {
    node: 'hq/brno',
    items,
    total: items.length,
    truncated: next !== undefined,
    ...(next === undefined ? {} : { next }),
  });

const tree: Routes = {
  [BELOW]: (call) =>
    call.query.includes('after=cursor')
      ? page([
          of(TWO, 'Printer1', { state: 'BLOCKED' }, 'STALE'),
          of(TWO, 'Device1', { model: 'XL', serialNumber: 'SN2' }, 'STALE'),
        ])
      : page(
          [
            of(ONE, 'Device1', { model: 'MK4', serialNumber: 'SN1' }),
            of(ONE, 'Printer1', { state: 'READY' }),
            // A store is not a printer.
            of('hq/brno/zabovresky', 'ContentStore1', { rootHash: null }),
          ],
          'cursor',
        ),
};

const storeOver = (routes: Routes) => {
  const stub = stubClient(routes);

  return { stub, store: new FractalPrinters(bind(stub.client)) };
};

const call = (node: string, method: string) =>
  `POST ${MOUNT}/nodes/${node}/interfaces/Printer1/1/methods/${method}`;

const FILE = { identity: 'sha256:x3AP', name: 'Benchy & Co (2).bgcode' };

describe('FractalPrinters', () => {
  it('has read nothing before load', () => {
    const { store } = storeOver({});

    expect({ loaded: store.loaded, printers: store.printers }).toEqual({
      loaded: false,
      printers: [],
    });
  });

  it('lists every printer below, over every page', async () => {
    const { store } = storeOver(tree);

    await store.load('hq/brno');

    expect(store.printers).toEqual([
      {
        node: ONE,
        id: '0190a1b2',
        model: 'MK4',
        serial: 'SN1',
        state: 'READY',
        staleSince: undefined,
      },
      {
        node: TWO,
        id: '0190c3d4',
        model: 'XL',
        serial: 'SN2',
        state: 'BLOCKED',
        staleSince: 1_793_700_000_000,
      },
    ]);
    expect(store.error).toBeUndefined();
  });

  it('keeps a refusal apart from a server with no printer', async () => {
    const empty = storeOver({ [BELOW]: page([]) });
    await empty.store.load('hq/brno');

    const refused = storeOver({
      [BELOW]: problem(403, 'core.authz/FORBIDDEN'),
    });
    await refused.store.load('hq/brno');

    expect({
      empty: [empty.store.loaded, empty.store.error],
      refused: [
        refused.store.loaded,
        refused.store.printers,
        (refused.store.error as { code: string }).code,
      ],
    }).toEqual({
      empty: [true, undefined],
      refused: [true, [], 'core.authz/FORBIDDEN'],
    });
  });

  it('asks once while a read is in flight', async () => {
    const { stub, store } = storeOver({ [BELOW]: page([]) });

    await Promise.all([store.load('hq/brno'), store.load('hq/brno')]);

    expect(stub.count(BELOW)).toBe(1);
  });

  it('says it is loading while it reads, and not after', async () => {
    const { store } = storeOver(tree);

    const read = store.load('hq/brno');
    const during = store.loading;
    await read;

    expect([during, store.loading]).toEqual([true, false]);
  });

  it('forgets everything on a reset, and a read on its way with it', async () => {
    const { store } = storeOver(tree);
    await store.load('hq/brno');

    const late = store.load('hq/brno');
    store.reset();
    await late;

    expect({
      loaded: store.loaded,
      loading: store.loading,
      printers: store.printers,
    }).toEqual({ loaded: false, loading: false, printers: [] });
  });

  it('replaces the printers once per read, and a loading flip leaves them alone', async () => {
    const { store } = storeOver(tree);
    let drawn = 0;
    let seen: unknown;
    const cleanup = $effect.root(() => {
      $effect(() => {
        seen = store.printers;
        drawn += 1;
      });
    });
    flushSync();

    await store.load('hq/brno');
    flushSync();

    expect([drawn, seen === store.printers]).toEqual([2, true]);
    cleanup();
  });

  it('names a file by its identity, with the name escaped', () => {
    expect(fractalUrlOf(FILE)).toBe(
      'fractal:///sha256:x3AP?name=Benchy%20%26%20Co%20%282%29.bgcode',
    );
  });

  it('prints a file on a printer that is ready', async () => {
    const { stub, store } = storeOver({
      [call(ONE, 'PrintFile')]: json(200, { node: ONE, result: null }),
    });

    const fault = await store.print(ONE, FILE, false);

    expect({
      fault,
      calls: stub.calls.map((one) => [one.path, one.body]),
    }).toEqual({
      fault: undefined,
      calls: [
        [
          `${MOUNT}/nodes/${ONE}/interfaces/Printer1/1/methods/PrintFile`,
          JSON.stringify([fractalUrlOf(FILE)]),
        ],
      ],
    });
  });

  it('marks a printer ready first when asked to', async () => {
    const { stub, store } = storeOver({
      [call(ONE, 'SetReady')]: json(200, { node: ONE, result: null }),
      [call(ONE, 'PrintFile')]: json(200, { node: ONE, result: null }),
    });

    await store.print(ONE, FILE, true);

    expect(stub.calls.map((one) => one.path.split('/').at(-1))).toEqual([
      'SetReady',
      'PrintFile',
    ]);
  });

  it('asks again while a printer it marked ready has not said so yet', async () => {
    let asked = 0;
    const stub = stubClient({
      [call(ONE, 'SetReady')]: json(200, { node: ONE, result: null }),
      [call(ONE, 'PrintFile')]: () => {
        asked += 1;

        return asked < 3
          ? json(200, {
              node: ONE,
              error: { code: 0x2013, message: 'state is BLOCKED' },
            })
          : json(200, { node: ONE, result: null });
      },
    });
    const waits: number[] = [];
    const store = new FractalPrinters(bind(stub.client), (ms) => {
      waits.push(ms);

      return Promise.resolve();
    });

    const fault = await store.print(ONE, FILE, true);

    expect({ fault, asked, waits: waits.length }).toEqual({
      fault: undefined,
      asked: 3,
      waits: 2,
    });
  });

  it('gives up after five tries, with what the printer last said', async () => {
    let asked = 0;
    const stub = stubClient({
      [call(ONE, 'SetReady')]: json(200, { node: ONE, result: null }),
      [call(ONE, 'PrintFile')]: () => {
        asked += 1;

        return json(200, {
          node: ONE,
          error: { code: 0x2013, message: 'state is BLOCKED' },
        });
      },
    });
    const store = new FractalPrinters(bind(stub.client), () =>
      Promise.resolve(),
    );

    const fault = await store.print(ONE, FILE, true);

    expect({
      code: fault instanceof CallRefused ? fault.code : fault,
      asked,
    }).toEqual({ code: '0x2013', asked: 5 });
  });

  it('asks once when the printer refuses for another reason', async () => {
    let asked = 0;
    const stub = stubClient({
      [call(ONE, 'SetReady')]: json(200, { node: ONE, result: null }),
      [call(ONE, 'PrintFile')]: () => {
        asked += 1;

        return json(200, {
          node: ONE,
          error: { code: 0x2012, message: 'the printer refused' },
        });
      },
    });
    const store = new FractalPrinters(bind(stub.client), () =>
      Promise.resolve(),
    );

    const fault = await store.print(ONE, FILE, true);

    expect({
      code: fault instanceof CallRefused ? fault.code : fault,
      asked,
    }).toEqual({ code: '0x2012', asked: 1 });
  });

  it('waits for a printer the core already calls ready, when told to', async () => {
    let asked = 0;
    const stub = stubClient({
      [call(ONE, 'PrintFile')]: () => {
        asked += 1;

        return asked < 2
          ? json(200, {
              node: ONE,
              error: { code: 0x2013, message: 'state is BLOCKED' },
            })
          : json(200, { node: ONE, result: null });
      },
    });
    const store = new FractalPrinters(bind(stub.client), () =>
      Promise.resolve(),
    );

    const fault = await store.print(ONE, FILE, false, true);

    expect({
      fault,
      calls: stub.calls.map((one) => one.path.split('/').at(-1)),
    }).toEqual({ fault: undefined, calls: ['PrintFile', 'PrintFile'] });
  });

  it('asks once for a printer it did not mark ready', async () => {
    let asked = 0;
    const { store } = storeOver({
      [call(ONE, 'PrintFile')]: () => {
        asked += 1;

        return json(200, {
          node: ONE,
          error: { code: 0x2013, message: 'state is BLOCKED' },
        });
      },
    });

    const fault = await store.print(ONE, FILE, false);

    expect({
      code: fault instanceof CallRefused ? fault.code : fault,
      asked,
    }).toEqual({ code: '0x2013', asked: 1 });
  });

  it('answers what the printer refused, and sends no print after it', async () => {
    const { stub, store } = storeOver({
      [call(ONE, 'SetReady')]: json(200, {
        node: ONE,
        error: { code: 0x2012, message: 'the printer refused' },
      }),
    });

    const fault = await store.print(ONE, FILE, true);

    expect({
      fault: fault instanceof CallRefused ? [fault.code, fault.message] : fault,
      calls: stub.calls.length,
    }).toEqual({ fault: ['0x2012', 'the printer refused'], calls: 1 });
  });

  it('answers a refusal of the server as it was thrown', async () => {
    const { store } = storeOver({
      [call(ONE, 'PrintFile')]: problem(
        403,
        'com.github.aux.prusa3d.fractal-link/CALL_DENIED',
      ),
    });

    const fault = await store.print(ONE, FILE, false);

    expect((fault as { code: string }).code).toBe(
      'com.github.aux.prusa3d.fractal-link/CALL_DENIED',
    );
  });

  const grantsOf = (items: { relation: string; subject: string }[]) => {
    const granted: unknown[] = [];

    return {
      granted,
      grants: {
        listGrants: () =>
          Promise.resolve({
            items: items.map((one) => ({ object: 'device:a', ...one })),
          }),
        writeGrant: (request: unknown) => {
          granted.push(request);

          return Promise.resolve({});
        },
      },
    };
  };

  it('lets the link operate a printer, as the person on the page', async () => {
    const { granted, grants } = grantsOf([]);
    const store = new FractalPrinters(
      bind(stubClient({}).client),
      undefined,
      grants,
    );

    await store.allow('a');

    expect({ granted, canAllow: store.canAllow }).toEqual({
      granted: [
        {
          path: { object_type: 'device', object_id: 'a' },
          body: { relation: 'operator', subject: 'sink:fractal' },
        },
      ],
      canAllow: true,
    });
  });

  it('reads with the printers which of them the link may not operate', async () => {
    const lacking = (items: { relation: string; subject: string }[]) =>
      new FractalPrinters(
        bind(stubClient(tree).client),
        undefined,
        grantsOf(items).grants,
      );
    const held = lacking([
      { relation: 'owner', subject: 'user:operator' },
      { relation: 'operator', subject: 'sink:fractal' },
    ]);
    const another = lacking([
      { relation: 'viewer', subject: 'sink:fractal' },
      { relation: 'operator', subject: 'sink:queue' },
    ]);
    const unasked = lacking([]);

    await Promise.all([
      held.load('hq/brno', ['a']),
      another.load('hq/brno', ['a']),
      unasked.load('hq/brno'),
    ]);

    expect({
      held: held.lacks('a'),
      another: another.lacks('a'),
      unasked: unasked.lacks('a'),
    }).toEqual({ held: false, another: true, unasked: false });
  });

  it('knows the link may operate a printer once it was let', async () => {
    const store = new FractalPrinters(
      bind(stubClient(tree).client),
      undefined,
      grantsOf([]).grants,
    );
    await store.load('hq/brno', ['a']);

    const before = store.lacks('a');
    await store.allow('a');

    expect({ before, after: store.lacks('a') }).toEqual({
      before: true,
      after: false,
    });
  });

  it('cannot let the link operate a printer without the grants of the core', () => {
    expect(storeOver({}).store.canAllow).toBe(false);
  });
});
