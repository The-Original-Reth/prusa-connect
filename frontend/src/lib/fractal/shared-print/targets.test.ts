import { describe, expect, it } from 'vitest';

import type { SharedPrinter } from '../../stores/fractal-printers.svelte';
import { sharedPrintTargetsOf } from './targets';

const printer = (
  node: string,
  state: string,
  staleSince?: number,
): SharedPrinter => ({
  node,
  id: node.slice(node.lastIndexOf('/') + 1),
  model: 'MK4',
  serial: `SN-${node.at(-1) ?? ''}`,
  state,
  staleSince,
});

const printers = [
  printer('hq/brno/a', 'READY'),
  printer('hq/brno/b', 'BLOCKED'),
  printer('hq/brno/c', 'PRINTING'),
  printer('hq/brno/zab/d', 'BLOCKED'),
  printer('hq/brno/zab/e', 'READY', 1_793_700_000_000),
];

const own = new Map([
  ['a', { name: 'Anna', state: 'READY', operable: true }],
  ['b', { name: 'Bob', state: 'IDLE', operable: true }],
  ['c', { name: 'Cid', state: 'PRINTING', operable: true }],
  // Another server's printer may carry an identifier this server also has.
  ['d', { name: 'Not mine', state: 'IDLE', operable: true }],
]);

describe('sharedPrintTargetsOf', () => {
  it('grades every printer under the server that shares the file', () => {
    expect(sharedPrintTargetsOf(printers, 'hq', 'hq/brno', own)).toEqual([
      {
        node: 'hq/brno/a',
        name: 'Anna',
        own: true,
        state: 'READY',
        ready: true,
        markReady: false,
        reason: undefined,
        staleSince: undefined,
      },
      {
        node: 'hq/brno/b',
        name: 'Bob',
        own: true,
        state: 'IDLE',
        ready: true,
        markReady: true,
        reason: undefined,
        staleSince: undefined,
      },
      {
        node: 'hq/brno/c',
        name: 'Cid',
        own: true,
        state: 'PRINTING',
        ready: false,
        markReady: false,
        reason: 'busy',
        staleSince: undefined,
      },
      {
        node: 'hq/brno/zab/d',
        name: 'MK4 SN-d',
        own: false,
        state: 'BLOCKED',
        ready: false,
        markReady: false,
        reason: 'notReady',
        staleSince: undefined,
      },
      {
        node: 'hq/brno/zab/e',
        name: 'MK4 SN-e',
        own: false,
        state: 'READY',
        ready: false,
        markReady: false,
        reason: 'stale',
        staleSince: 1_793_700_000_000,
      },
    ]);
  });

  it('believes the core about a printer of this server', () => {
    const lagging = [
      // The core already has it ready, and the tree has not heard yet.
      printer('hq/brno/a', 'BLOCKED'),
      // The core already has it printing, and the tree still says ready.
      printer('hq/brno/c', 'READY'),
    ];

    expect(
      sharedPrintTargetsOf(lagging, 'hq', 'hq/brno', own).map((one) => [
        one.name,
        one.state,
        one.ready,
        one.markReady,
      ]),
    ).toEqual([
      ['Anna', 'READY', true, false],
      ['Cid', 'PRINTING', false, false],
    ]);
  });

  it('blocks a printer of this server the person may not operate', () => {
    expect(
      sharedPrintTargetsOf(
        [printer('hq/brno/a', 'READY')],
        'hq',
        'hq/brno',
        new Map([['a', { name: 'Anna', state: 'READY', operable: false }]]),
      ).map((one) => [one.ready, one.reason]),
    ).toEqual([[false, 'notAllowed']]);
  });

  it('tells a printer that waits for a person from one that is at work', () => {
    expect(
      sharedPrintTargetsOf(
        [
          printer('hq/brno/zab/x', 'BLOCKED'),
          printer('hq/brno/zab/y', 'ERROR'),
        ],
        'hq',
        'hq/brno',
        own,
      ).map((one) => one.reason),
    ).toEqual(['notReady', 'busy']);
  });

  it('keeps a server whose name only starts the same apart', () => {
    expect(
      sharedPrintTargetsOf(
        [printer('hq/brno2/x', 'READY')],
        'hq/brno',
        'hq',
        own,
      ),
    ).toEqual([]);
  });

  it('offers a file of a server below only to the printers under it', () => {
    expect(
      sharedPrintTargetsOf(printers, 'hq/brno/zab', 'hq/brno', own).map(
        (one) => one.node,
      ),
    ).toEqual(['hq/brno/zab/d', 'hq/brno/zab/e']);
  });
});
