import { describe, expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import { ApiError } from '@prusa/connect';
import { Toaster } from '@prusa/connect-ui/primitives';

import { device } from '../../../test/devices';
import {
  FractalPrinters,
  type FractalPrintersClient,
} from '../../stores/fractal-printers.svelte';
import type { SharedEntry } from '../../stores/fractal-stores.svelte';
import SharedPrintDialog from './shared-print-dialog.svelte';
import { administeredOf } from './targets';

const HERE = 'hq/brno';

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

const printerOf = (
  id: string,
  state: string,
  status: 'OK' | 'STALE' = 'OK',
) => [
  of(`${HERE}/${id}`, 'Printer1', { state }, status),
  of(`${HERE}/${id}`, 'Device1', { model: 'MK4', serialNumber: id }, status),
];

interface Sent {
  node: string;
  method: string;
}

const over = async (
  items: ReturnType<typeof of>[],
  refuse: Record<string, { code: number; message: string }> = {},
) => {
  const sent: Sent[] = [];
  // What the server answers a read with, which a test may change, and a
  // gate a test may hold every call behind.
  const server = {
    items,
    reads: 0,
    gate: Promise.resolve(),
    read: Promise.resolve(),
    fail: false,
    // What one call is refused with, when a test decides call by call.
    refuseOnce: undefined as
      (() => { code: number; message: string } | undefined) | undefined,
  };
  const client: FractalPrintersClient = {
    listFractalInterfaces: async () => {
      server.reads += 1;
      await server.read;
      if (server.fail) throw new Error('the link is down');

      return {
        node: HERE,
        items: server.items,
        total: server.items.length,
        truncated: false,
      };
    },
    callFractalMethod: async ({ path }) => {
      sent.push({ node: path.path, method: path.method });
      await server.gate;
      const error = server.refuseOnce?.() ?? refuse[path.path];

      return {
        node: path.path,
        ...(error === undefined ? {} : { error }),
      };
    },
  };
  // The grants the person on the page wrote, the printers the link may
  // operate already, and a refusal a test may set.
  const granted: unknown[] = [];
  const grants = {
    refuse: undefined as Error | undefined,
    held: [] as string[],
    asked: [] as string[],
    listGrants: ({ path }: { path: { object_id: string } }) => {
      grants.asked.push(path.object_id);

      return Promise.resolve({
        items: grants.held.includes(path.object_id)
          ? [
              {
                object: `device:${path.object_id}`,
                relation: 'operator',
                subject: 'sink:fractal',
              },
            ]
          : [],
      });
    },
    writeGrant: (request: unknown) => {
      if (grants.refuse !== undefined) return Promise.reject(grants.refuse);
      granted.push(request);
      sent.push({ node: 'grant', method: 'writeGrant' });

      return Promise.resolve({});
    },
  };
  const printers = new FractalPrinters(client, undefined, grants);
  await printers.load(HERE);

  return { printers, sent, server, granted, grants };
};

const file: SharedEntry = {
  store: { node: 'hq', instance: 'local', root: 'r', staleSince: undefined },
  path: 'projects/benchy.bgcode',
  name: 'benchy.bgcode',
  folder: false,
  size: 2048,
  identity: 'sha256:x3AP',
};

// The page reads the grants with the printers when it opens the dialog, so a
// test with a printer the person administers reads them the same way.
const open = async (
  printers: FractalPrinters,
  closed: boolean[] = [],
  devices = [device({ id: 'none' })],
) => {
  const administered = administeredOf(devices);
  if (administered.length > 0) await printers.load(HERE, administered);

  return render(SharedPrintDialog, {
    props: {
      open: true,
      onOpenChange: (next: boolean) => {
        closed.push(next);
      },
      file,
      here: HERE,
      printers,
      devices,
    },
  });
};

const send = () => page.getByRole('button', { name: 'Print', exact: true });

describe('SharedPrintDialog', () => {
  it('sends nothing until a printer is ticked', async () => {
    const { printers, sent } = await over([
      ...printerOf('a', 'READY'),
      ...printerOf('b', 'READY'),
    ]);
    await open(printers);

    await expect.element(send()).toBeDisabled();
    await send().click({ force: true });

    expect(sent).toEqual([]);
  });

  it('prints on the ticked printers and closes', async () => {
    const { printers, sent } = await over([
      ...printerOf('a', 'READY'),
      ...printerOf('b', 'READY'),
    ]);
    const closed: boolean[] = [];
    await open(printers, closed);

    await page.getByRole('checkbox', { name: 'MK4 a' }).click();
    await send().click();

    await expect.poll(() => closed).toEqual([false]);
    expect(sent).toEqual([{ node: `${HERE}/a`, method: 'PrintFile' }]);
  });

  it('leaves an idle printer for the person to tick, since it is marked ready', async () => {
    const { printers } = await over(printerOf('a', 'BLOCKED'));
    await open(
      printers,
      [],
      [device({ id: 'a', name: 'Anna', state: { '/state': 'IDLE' } })],
    );

    await expect
      .element(page.getByRole('checkbox', { name: 'Anna' }))
      .toBeEnabled();
    await expect
      .element(page.getByRole('checkbox', { name: 'Anna' }))
      .not.toBeChecked();
  });

  it('asks again for a printer of this server that the tree has not caught up on', async () => {
    const { printers, sent, server } = await over(printerOf('a', 'READY'));
    let asked = 0;
    server.refuseOnce = () => {
      asked += 1;

      return asked === 1
        ? { code: 0x2013, message: 'state is BLOCKED' }
        : undefined;
    };
    const closed: boolean[] = [];
    await open(printers, closed, [
      device({ id: 'a', name: 'Anna', state: { '/state': 'READY' } }),
    ]);

    await send().click();

    await expect.poll(() => closed, { timeout: 5000 }).toEqual([false]);
    expect(sent.map((one) => one.method)).toEqual(['PrintFile', 'PrintFile']);
  });

  it('marks no printer ready that was ticked while it was ready', async () => {
    const { printers, sent } = await over(printerOf('a', 'READY'));
    const view = await open(
      printers,
      [],
      [device({ id: 'a', name: 'Anna', state: { '/state': 'READY' } })],
    );
    await expect
      .element(page.getByRole('checkbox', { name: 'Anna' }))
      .toBeChecked();

    // The printer stops being ready: it is idle now, and a tick given to a
    // ready printer says nothing about its bed.
    await view.rerender({
      devices: [device({ id: 'a', name: 'Anna', state: { '/state': 'IDLE' } })],
    });

    await expect.element(send()).toBeDisabled();
    await send().click({ force: true });
    expect(sent).toEqual([]);

    // Ticking it again as an idle printer is the person's own word.
    await page.getByRole('checkbox', { name: 'Anna' }).click();
    await page.getByRole('checkbox', { name: 'Anna' }).click();
    await send().click();

    await expect
      .poll(() => sent.map((one) => one.method))
      .toEqual(['SetReady', 'PrintFile']);
  });

  it('blocks a printer of this server the person may not operate', async () => {
    const { printers } = await over(printerOf('a', 'READY'));
    await open(
      printers,
      [],
      [
        device({
          id: 'a',
          name: 'Anna',
          state: { '/state': 'READY' },
          actions: ['observe'],
        }),
      ],
    );

    await expect
      .element(page.getByRole('checkbox', { name: 'Anna' }))
      .toBeDisabled();
    await expect
      .element(page.getByText('You may not operate this printer.'))
      .toBeVisible();
  });

  it('reads the printers again when the answer of another file lands', async () => {
    const { printers, server } = await over(printerOf('a', 'READY'));
    let answer = (): void => undefined;
    server.gate = new Promise<void>((resolve) => {
      answer = resolve;
    });
    const view = await open(printers);

    await send().click();
    await view.rerender({ open: false });
    await view.rerender({
      open: true,
      file: { ...file, path: 'projects/other.bgcode', name: 'other.bgcode' },
    });
    const before = server.reads;
    answer();

    await expect.poll(() => server.reads).toBe(before + 1);
    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 a' }))
      .toBeChecked();
  });

  it('ticks the one printer when a list that was empty fills', async () => {
    const { printers, server } = await over([]);
    await open(printers);

    server.items = printerOf('a', 'READY');
    await page.getByRole('button', { name: 'Refresh' }).click();

    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 a' }))
      .toBeChecked();
  });

  it('marks an idle printer of this server ready, then prints', async () => {
    const { printers, sent } = await over(printerOf('a', 'BLOCKED'));
    await open(
      printers,
      [],
      [device({ id: 'a', name: 'Anna', state: { '/state': 'IDLE' } })],
    );

    await expect
      .element(page.getByText('Idle. It is marked ready before the print.'))
      .toBeVisible();
    await expect.element(page.getByText('Idle', { exact: true })).toBeVisible();
    await page.getByRole('checkbox', { name: 'Anna' }).click();
    await send().click();

    await expect
      .poll(() => sent.map((one) => one.method))
      .toEqual(['SetReady', 'PrintFile']);
  });

  it('blocks a printer that is not ready, and says why', async () => {
    const { printers } = await over([
      ...printerOf('a', 'BLOCKED'),
      ...printerOf('b', 'READY', 'STALE'),
      ...printerOf('c', 'PRINTING'),
    ]);
    await open(printers);

    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 a' }))
      .toBeDisabled();
    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 c' }))
      .toBeDisabled();
    await expect
      .element(page.getByText('It cannot start a print in this state.'))
      .toBeVisible();
    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 b' }))
      .toBeDisabled();
    await expect
      .element(
        page.getByText(
          'It is not ready. Mark it ready on the printer, then refresh.',
        ),
      )
      .toBeVisible();
    await expect.element(page.getByText(/No report since/)).toBeVisible();
    await expect
      .element(page.getByText('No printer is ready to start a print.'))
      .toBeVisible();
  });

  it('ticks no blocked printer inside a shift-click range', async () => {
    const { printers } = await over([
      ...printerOf('a', 'READY'),
      ...printerOf('b', 'PRINTING'),
      ...printerOf('c', 'READY'),
    ]);
    await open(printers);

    await page.getByRole('checkbox', { name: 'MK4 a' }).click();
    await page
      .getByRole('checkbox', { name: 'MK4 c' })
      .click({ modifiers: ['Shift'] });

    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 c' }))
      .toBeChecked();
    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 b' }))
      .not.toBeChecked();
  });

  it('stays open on a refusal, with the sentence for its code', async () => {
    const { printers } = await over(printerOf('a', 'READY'), {
      [`${HERE}/a`]: { code: 0x2013, message: 'state is BLOCKED' },
    });
    const closed: boolean[] = [];
    await open(printers, closed);

    await send().click();

    await expect
      .element(page.getByText('The printer is not ready.'))
      .toBeVisible();
    await expect.element(page.getByText('state is BLOCKED')).toBeVisible();
    await expect.element(send()).not.toHaveAttribute('aria-busy', 'true');
    expect(closed).toEqual([]);
  });

  const WILL_ALLOW =
    'The print gives the Fractal link the right to operate this printer. The right stays after the print.';
  const mine = (actions: string[]) => [
    device({ id: 'a', name: 'Anna', state: { '/state': 'READY' }, actions }),
  ];
  const ADMIN = ['observe', 'operate', 'administer'];

  it('gives the link the right to operate a printer, then prints', async () => {
    const { printers, sent, granted } = await over(printerOf('a', 'READY'));
    await open(printers, [], mine(ADMIN));

    await expect.element(page.getByText(WILL_ALLOW)).toBeVisible();
    await page.getByRole('checkbox', { name: 'Anna' }).click();
    await send().click();

    await expect
      .poll(() => sent.map((one) => one.method))
      .toEqual(['writeGrant', 'PrintFile']);
    expect(granted).toEqual([
      {
        path: { object_type: 'device', object_id: 'a' },
        body: { relation: 'operator', subject: 'sink:fractal' },
      },
    ]);
  });

  it('leaves a printer the link would be let operate for the person to tick', async () => {
    const { printers } = await over(printerOf('a', 'READY'));
    await open(printers, [], mine(ADMIN));

    await expect.element(page.getByText(WILL_ALLOW)).toBeVisible();
    await expect
      .element(page.getByRole('checkbox', { name: 'Anna' }))
      .not.toBeChecked();
  });

  it('writes no grant for a printer the link may operate already', async () => {
    const { printers, sent, grants } = await over(printerOf('a', 'READY'));
    grants.held = ['a'];
    await open(printers, [], mine(ADMIN));

    await expect
      .element(page.getByRole('checkbox', { name: 'Anna' }))
      .toBeChecked();
    await expect.element(page.getByText(WILL_ALLOW)).not.toBeInTheDocument();
    await send().click();

    await expect
      .poll(() => sent.map((one) => one.method))
      .toEqual(['PrintFile']);
  });

  it('sends no print to a printer whose grant the server refused', async () => {
    const { printers, sent, grants } = await over(printerOf('a', 'READY'));
    grants.refuse = new Error('you may not write grants');
    await open(printers, [], mine(ADMIN));

    await page.getByRole('checkbox', { name: 'Anna' }).click();
    await send().click();

    await expect
      .element(page.getByText('you may not write grants'))
      .toBeVisible();
    expect(sent).toEqual([]);
  });

  it('reads no grant again when the devices of this server change', async () => {
    const { printers, grants } = await over(printerOf('a', 'READY'));
    const screen = await open(printers, [], mine(ADMIN));
    await expect.element(page.getByText(WILL_ALLOW)).toBeVisible();

    for (let patch = 0; patch < 5; patch += 1) {
      await screen.rerender({ devices: mine(ADMIN) });
    }

    await expect.element(page.getByText(WILL_ALLOW)).toBeVisible();
    expect(grants.asked).toEqual(['a']);
  });

  it('asks about no grant for a person who does not administer the printer', async () => {
    const { printers, grants } = await over(printerOf('a', 'READY'));
    await open(printers, [], mine(['observe', 'operate']));

    await expect
      .element(page.getByRole('checkbox', { name: 'Anna' }))
      .toBeChecked();
    await expect.element(page.getByText(WILL_ALLOW)).not.toBeInTheDocument();
    expect(grants.asked).toEqual([]);
  });

  it('ticks the one printer that can print, and no more than one', async () => {
    const one = await over(printerOf('a', 'READY'));
    const first = await open(one.printers);

    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 a' }))
      .toBeChecked();
    await first.unmount();

    const two = await over([
      ...printerOf('a', 'READY'),
      ...printerOf('b', 'READY'),
    ]);
    await open(two.printers);

    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 a' }))
      .not.toBeChecked();
  });

  it('ticks the one printer when the printers answer after it opened', async () => {
    const { printers } = await over(printerOf('a', 'READY'));
    printers.reset();
    await open(printers);

    await printers.load(HERE);

    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 a' }))
      .toBeChecked();
  });

  it('sends no second print when reopened while a send is on its way', async () => {
    const { printers, sent, server } = await over(printerOf('a', 'READY'));
    let answer = (): void => undefined;
    server.gate = new Promise<void>((resolve) => {
      answer = resolve;
    });
    const view = await open(printers);

    await send().click();
    await view.rerender({ open: false });
    await view.rerender({ open: true });

    await expect.element(page.getByRole('dialog')).toBeVisible();
    await expect
      .element(page.getByRole('button', { name: 'Sending…' }))
      .toBeDisabled();
    answer();
    expect(sent).toEqual([{ node: `${HERE}/a`, method: 'PrintFile' }]);
  });

  it('leaves the ticks of a person alone when a read answers later', async () => {
    const { printers, server } = await over([
      ...printerOf('a', 'READY'),
      ...printerOf('b', 'READY'),
    ]);
    let answer = (): void => undefined;
    server.read = new Promise<void>((resolve) => {
      answer = resolve;
    });
    const reading = printers.load(HERE);
    await open(printers);

    await page.getByRole('checkbox', { name: 'MK4 b' }).click();
    server.items = [...printerOf('a', 'READY'), ...printerOf('b', 'PRINTING')];
    answer();
    await reading;

    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 b' }))
      .toBeDisabled();
    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 a' }))
      .not.toBeChecked();
  });

  it('ticks the one printer once a read that failed first answers', async () => {
    const { printers, server } = await over(printerOf('a', 'READY'));
    printers.reset();
    server.fail = true;
    await printers.load(HERE);
    await open(printers);

    server.fail = false;
    await page.getByRole('button', { name: 'Refresh' }).click();

    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 a' }))
      .toBeChecked();
  });

  it('keeps the answer of one file out of the dialog of another', async () => {
    const { printers, server } = await over(printerOf('a', 'READY'), {
      [`${HERE}/a`]: { code: 0x2013, message: 'state is BLOCKED' },
    });
    let answer = (): void => undefined;
    server.gate = new Promise<void>((resolve) => {
      answer = resolve;
    });
    await render(Toaster);
    const closed: boolean[] = [];
    const view = await open(printers, closed);

    await send().click();
    await view.rerender({ open: false });
    await view.rerender({
      open: true,
      file: {
        ...file,
        path: 'projects/other.bgcode',
        name: 'other.bgcode',
        identity: 'sha256:other',
      },
    });
    answer();

    await expect
      .element(page.getByText('1 printer refused the print'))
      .toBeVisible();
    await expect.element(page.getByText('other.bgcode').first()).toBeVisible();
    expect({
      closed,
      shown: page.getByText('The printer is not ready.').query(),
    }).toEqual({ closed: [], shown: null });
  });

  it('sends nothing while the printers could not be read', async () => {
    const { printers, sent, server } = await over(printerOf('a', 'READY'));
    await open(printers);
    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 a' }))
      .toBeChecked();

    server.fail = true;
    await page.getByRole('button', { name: 'Refresh' }).click();

    await expect.element(page.getByRole('alert')).toBeVisible();
    await expect.element(send()).toBeDisabled();
    expect(sent).toEqual([]);
  });

  it('reads the printers again on Refresh, and after a refusal', async () => {
    const { printers, server } = await over(printerOf('a', 'PRINTING'), {
      [`${HERE}/a`]: { code: 0x2013, message: 'state is BLOCKED' },
    });
    await open(printers);

    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 a' }))
      .toBeDisabled();

    server.items = printerOf('a', 'READY');
    await page.getByRole('button', { name: 'Refresh' }).click();

    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 a' }))
      .toBeEnabled();

    await page.getByRole('checkbox', { name: 'MK4 a' }).click();
    await send().click();

    await expect
      .element(page.getByText('The printer is not ready.'))
      .toBeVisible();
    expect(server.reads).toBe(3);
  });

  it('keeps the refused printers when another took the print', async () => {
    const { printers, sent } = await over(
      [...printerOf('a', 'READY'), ...printerOf('b', 'READY')],
      { [`${HERE}/b`]: { code: 0x2012, message: 'printer said no' } },
    );
    await render(Toaster);
    const closed: boolean[] = [];
    await open(printers, closed);

    await page.getByRole('checkbox', { name: 'MK4 a' }).click();
    await page.getByRole('checkbox', { name: 'MK4 b' }).click();
    await send().click();

    await expect
      .element(page.getByText('The printer refused the print.'))
      .toBeVisible();
    await expect.element(page.getByText('Sent to 1 printer')).toBeVisible();
    await expect
      .element(page.getByRole('checkbox', { name: 'MK4 a' }))
      .not.toBeChecked();
    expect({ closed, sent: sent.length }).toEqual({ closed: [], sent: 2 });
  });

  it('says a refusal that arrives after the dialog closed', async () => {
    const { printers, server } = await over(printerOf('a', 'READY'), {
      [`${HERE}/a`]: { code: 0x2013, message: 'state is BLOCKED' },
    });
    let answer = (): void => undefined;
    server.gate = new Promise<void>((resolve) => {
      answer = resolve;
    });
    await render(Toaster);
    const closed: boolean[] = [];
    const view = await open(printers, closed);

    await send().click();
    await page.getByRole('button', { name: 'Cancel' }).click();
    await view.rerender({ open: false });
    answer();

    await expect
      .element(page.getByText('1 printer refused the print'))
      .toBeVisible();
  });

  it('keeps its file on screen while it closes', async () => {
    const { printers } = await over(printerOf('a', 'READY'));
    const view = await open(printers);

    await view.rerender({ open: false, file: undefined });

    expect(page.getByText(/This server knows no printer/).query()).toBeNull();
  });

  it('says no printer can reach the file, which is not a failure', async () => {
    const { printers } = await over([]);
    await open(printers);

    await expect
      .element(page.getByText(/This server knows no printer under hq/))
      .toBeVisible();
  });

  it('shows a refused read of the printers as a fault', async () => {
    const printers = new FractalPrinters({
      listFractalInterfaces: () =>
        Promise.reject(
          new ApiError(403, {
            type: 'about:blank',
            status: 403,
            code: 'core.authz/FORBIDDEN',
            title: 'refused',
            detail: 'this person may not read the link',
            params: {},
            retryable: false,
          }),
        ),
      callFractalMethod: () => Promise.reject(new Error('not called')),
    });
    await printers.load(HERE);
    await open(printers);

    await expect.element(page.getByText('core.authz/FORBIDDEN')).toBeVisible();
  });
});
