import type { StreamEvent } from '@prusa/connect';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ServerHealth } from './server-health.svelte';
import type {
  ConnectorRollup,
  HealthClient,
  ReadinessReport,
} from './services/health';

// A printer that comes and goes while the Health tab is open must show on it
// without a reload. The tab reads the readiness and the connector rollup once,
// and then follows the fleet's events, as the Printers page does.

const report: ReadinessReport = {
  app: 'served',
  blocked: [],
  declared: 1,
  instances: [],
  ready: true,
  serving: 1,
};

const rollupOf = (
  connected: number,
  disconnected: number,
): ConnectorRollup => ({
  connector: 'xbuddy',
  counts: { connected, disconnected },
  degraded: [],
  degraded_truncated: 0,
  status: disconnected === 0 ? 'pass' : 'degraded',
  total: connected + disconnected,
});

// A client that answers the connector read from a list, one answer per read,
// and counts both reads.
const clientOf = (answers: readonly ConnectorRollup[]) => {
  const reads = { readiness: 0, connectors: 0 };
  const client: HealthClient = {
    getReadiness: () => {
      reads.readiness += 1;

      return Promise.resolve(report);
    },
    getConnectorHealth: () => {
      const answer = answers[Math.min(reads.connectors, answers.length - 1)];
      reads.connectors += 1;

      return Promise.resolve({ items: answer === undefined ? [] : [answer] });
    },
  };

  return { client, reads };
};

const eventOf = (type: string, deviceId = 'mk4-01'): StreamEvent =>
  // The cast stands in for the narrowed union the SDK yields for one type.
  ({
    type,
    id: '1',
    payload: { device_id: deviceId },
    envelope: { subject: `device:${deviceId}` },
  }) as StreamEvent;

const fakeFleet = () => {
  let listener: ((event: StreamEvent) => void) | undefined;
  const fleet = {
    subscribe: (next: (event: StreamEvent) => void) => {
      listener = next;

      return () => {
        listener = undefined;
      };
    },
  };

  return { fleet, emit: (event: StreamEvent) => listener?.(event) };
};

// The store waits a moment after an event, so a burst of them is one read.
const SOON = 100;
const LATER = 2000;

describe('ServerHealth following the fleet', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it.each([
    'com.prusa.connect.device.departed',
    'com.prusa.connect.device.presence.changed',
    'com.prusa.connect.device.arrived',
    // A rename or a retirement: the rollup names the printers and leaves a
    // retired one out.
    'com.prusa.connect.device.record.changed',
  ])('reads the connectors again when %s arrives', async (type) => {
    const { client, reads } = clientOf([rollupOf(1, 0), rollupOf(0, 1)]);
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    await health.load();
    health.watch(fleet);
    expect(health.connectors[0]?.status).toBe('pass');

    emit(eventOf(type));
    await vi.advanceTimersByTimeAsync(SOON);
    expect(reads.connectors).toBe(1);

    await vi.advanceTimersByTimeAsync(LATER);
    expect(reads.connectors).toBe(2);
    expect(health.connectors[0]?.status).toBe('degraded');
    expect(health.connectors[0]?.counts.disconnected).toBe(1);
  });

  it('leaves the readiness alone, because a printer does not change it', async () => {
    const { client, reads } = clientOf([rollupOf(1, 0), rollupOf(0, 1)]);
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    await health.load();
    health.watch(fleet);

    emit(eventOf('com.prusa.connect.device.presence.changed'));
    await vi.advanceTimersByTimeAsync(LATER);

    expect(reads.connectors).toBe(2);
    expect(reads.readiness).toBe(1);
  });

  it('folds the events of the next second into one read', async () => {
    const { client, reads } = clientOf([rollupOf(2, 0), rollupOf(0, 2)]);
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    await health.load();
    health.watch(fleet);

    emit(eventOf('com.prusa.connect.device.presence.changed', 'a'));
    await vi.advanceTimersByTimeAsync(500);
    emit(eventOf('com.prusa.connect.device.presence.changed', 'b'));
    await vi.advanceTimersByTimeAsync(400);
    emit(eventOf('com.prusa.connect.device.departed', 'a'));
    expect(reads.connectors).toBe(1);

    await vi.advanceTimersByTimeAsync(LATER);
    expect(reads.connectors).toBe(2);
  });

  it('ignores events that do not move a printer in or out', async () => {
    const { client, reads } = clientOf([rollupOf(1, 0), rollupOf(0, 1)]);
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    await health.load();
    health.watch(fleet);

    emit(eventOf('com.prusa.connect.device.state.changed'));
    emit(eventOf('com.prusa.connect.device.job.started'));
    emit(eventOf('com.prusa.connect.device.link.changed'));
    await vi.advanceTimersByTimeAsync(LATER);

    expect(reads.connectors).toBe(1);
  });

  it('reads again after the stream lost events, which may have held a printer', async () => {
    const { client, reads } = clientOf([rollupOf(1, 0), rollupOf(0, 1)]);
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    await health.load();
    health.watch(fleet);

    emit(eventOf('com.prusa.connect.stream.continuity.lost'));
    await vi.advanceTimersByTimeAsync(LATER);

    expect(reads.connectors).toBe(2);
    expect(health.connectors[0]?.status).toBe('degraded');
  });

  const withdrawnOf = (origin: string): StreamEvent =>
    ({
      type: 'com.prusa.connect.stream.origin.withdrawn',
      id: '1',
      payload: { origin },
    }) as StreamEvent;

  it('reads again when this person may no longer see a printer', async () => {
    const { client, reads } = clientOf([rollupOf(2, 0), rollupOf(1, 0)]);
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    await health.load();
    health.watch(fleet);

    emit(withdrawnOf('device:mk4-01'));
    await vi.advanceTimersByTimeAsync(LATER);

    expect(reads.connectors).toBe(2);
    expect(health.connectors[0]?.total).toBe(1);
  });

  it('makes no read when what was withdrawn is not a printer', async () => {
    const { client, reads } = clientOf([rollupOf(2, 0), rollupOf(1, 0)]);
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    await health.load();
    health.watch(fleet);

    emit(withdrawnOf('camera:cam-01'));
    await vi.advanceTimersByTimeAsync(LATER);

    expect(reads.connectors).toBe(1);
  });

  it('stops following when the watch is stopped, and drops a read it was waiting to make', async () => {
    const { client, reads } = clientOf([rollupOf(1, 0), rollupOf(0, 1)]);
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    await health.load();
    const stop = health.watch(fleet);

    emit(eventOf('com.prusa.connect.device.departed'));
    stop();
    await vi.advanceTimersByTimeAsync(LATER);
    expect(reads.connectors).toBe(1);

    emit(eventOf('com.prusa.connect.device.departed'));
    await vi.advanceTimersByTimeAsync(LATER);
    expect(reads.connectors).toBe(1);
  });

  it('makes no read for a person who signed out while one was waiting', async () => {
    const { client, reads } = clientOf([rollupOf(1, 0), rollupOf(0, 1)]);
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    await health.load();
    health.watch(fleet);

    emit(eventOf('com.prusa.connect.device.departed'));
    health.reset();
    await vi.advanceTimersByTimeAsync(LATER);

    expect(reads.connectors).toBe(1);
    expect(health.connectors).toEqual([]);
  });

  // A client whose connector reads after the first wait until the test answers
  // them, so the test chooses the order the answers arrive in.
  const heldClientOf = (first: ConnectorRollup) => {
    const held: {
      resolve: (rollup: ConnectorRollup) => void;
      reject: (reason: unknown) => void;
    }[] = [];
    let reads = 0;
    const client: HealthClient = {
      getReadiness: () => Promise.resolve(report),
      getConnectorHealth: () => {
        reads += 1;
        if (reads === 1) return Promise.resolve({ items: [first] });

        return new Promise((resolve, reject) => {
          held.push({
            resolve: (rollup) => {
              resolve({ items: [rollup] });
            },
            reject,
          });
        });
      },
    };

    return { client, held };
  };

  // A client whose every connector read, the first included, waits until the
  // test answers it, and which keeps the signal each read was given.
  const allHeldClient = () => {
    const held: {
      resolve: (rollup: ConnectorRollup) => void;
      reject: (reason: unknown) => void;
      signal: AbortSignal | undefined;
    }[] = [];
    const client: HealthClient = {
      getReadiness: () => Promise.resolve(report),
      getConnectorHealth: (_options, signal) =>
        new Promise((resolve, reject) => {
          held.push({
            resolve: (rollup) => {
              resolve({ items: [rollup] });
            },
            reject,
            signal,
          });
        }),
    };

    return { client, held };
  };

  it('reads again after an event that came while the first read was out', async () => {
    // The server answers the first read before the printer goes away, and the
    // answer reaches the page after the event that says so.
    let answer: (rollup: ConnectorRollup) => void = () => undefined;
    let reads = 0;
    const client: HealthClient = {
      getReadiness: () => Promise.resolve(report),
      getConnectorHealth: () => {
        reads += 1;
        if (reads > 1) return Promise.resolve({ items: [rollupOf(0, 1)] });

        return new Promise((resolve) => {
          answer = (rollup) => {
            resolve({ items: [rollup] });
          };
        });
      },
    };
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    const loading = health.load();
    health.watch(fleet);
    emit(eventOf('com.prusa.connect.device.departed'));
    answer(rollupOf(1, 0));
    await loading;
    await vi.advanceTimersByTimeAsync(LATER);

    expect(reads).toBe(2);
    expect(health.connectors[0]?.status).toBe('degraded');
  });

  it('makes no read for an event before anything was read, as the first read is still to come', async () => {
    const { client, reads } = clientOf([rollupOf(1, 0), rollupOf(0, 1)]);
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    await health.load();
    health.watch(fleet);
    health.reset();

    emit(eventOf('com.prusa.connect.device.departed'));
    await vi.advanceTimersByTimeAsync(LATER);

    expect(reads.connectors).toBe(1);
    expect(health.connectors).toEqual([]);
  });

  it('drops the answer of a read that a newer load replaced', async () => {
    const { client, held } = allHeldClient();
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    const first = health.load();
    held[0]?.resolve(rollupOf(1, 0));
    await first;
    health.watch(fleet);

    // An event starts a read that the server is slow to answer, and the
    // screen is opened again while it is out.
    emit(eventOf('com.prusa.connect.device.departed'));
    await vi.advanceTimersByTimeAsync(LATER);
    const again = health.load();
    expect(held).toHaveLength(3);
    expect(held[1]?.signal?.aborted).toBe(true);

    // The load answers with the newer state, and the replaced read answers
    // after it with the state from before.
    held[2]?.resolve(rollupOf(0, 1));
    await again;
    held[1]?.resolve(rollupOf(1, 0));
    await vi.advanceTimersByTimeAsync(0);

    expect(health.connectors[0]?.status).toBe('degraded');
  });

  it('reads once more after a read that was out when an event came', async () => {
    const { client, held } = heldClientOf(rollupOf(1, 0));
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    await health.load();
    health.watch(fleet);

    emit(eventOf('com.prusa.connect.device.departed'));
    await vi.advanceTimersByTimeAsync(LATER);
    emit(eventOf('com.prusa.connect.device.arrived'));
    await vi.advanceTimersByTimeAsync(LATER);
    // One read at a time: the second event waits for the first read.
    expect(held).toHaveLength(1);

    held[0]?.resolve(rollupOf(0, 1));
    await vi.advanceTimersByTimeAsync(0);
    expect(health.connectors[0]?.status).toBe('degraded');

    await vi.advanceTimersByTimeAsync(LATER);
    expect(held).toHaveLength(2);
    held[1]?.resolve(rollupOf(1, 0));
    await vi.advanceTimersByTimeAsync(0);

    expect(health.connectors[0]?.status).toBe('pass');
  });

  it('keeps the last printers it read, with the fault, when a later read fails', async () => {
    const { client, held } = heldClientOf(rollupOf(1, 0));
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    await health.load();
    health.watch(fleet);

    emit(eventOf('com.prusa.connect.device.departed'));
    await vi.advanceTimersByTimeAsync(LATER);
    held[0]?.reject(new Error('the server did not answer'));
    await vi.advanceTimersByTimeAsync(0);

    expect(health.connectorsError).toBeDefined();
    expect(health.connectors[0]?.status).toBe('pass');

    // The next read that answers clears the fault.
    emit(eventOf('com.prusa.connect.device.arrived'));
    await vi.advanceTimersByTimeAsync(LATER);
    held[1]?.resolve(rollupOf(0, 1));
    await vi.advanceTimersByTimeAsync(0);

    expect(health.connectorsError).toBeUndefined();
    expect(health.connectors[0]?.status).toBe('degraded');
  });

  it('shows the first answer when an event came while the first read was out for over a second', async () => {
    const { client, held } = allHeldClient();
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    const loading = health.load();
    health.watch(fleet);
    emit(eventOf('com.prusa.connect.device.departed'));
    await vi.advanceTimersByTimeAsync(LATER);

    held[0]?.resolve(rollupOf(1, 1));
    await loading;

    expect(health.loaded).toBe(true);
    expect(health.connectors[0]?.status).toBe('degraded');
  });

  it('waits for the first read before it reads again, and then reads once more', async () => {
    const { client, held } = allHeldClient();
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    const loading = health.load();
    health.watch(fleet);
    emit(eventOf('com.prusa.connect.device.departed'));
    await vi.advanceTimersByTimeAsync(LATER);
    // The wait is over, and the first read is still out: no second read yet.
    expect(held).toHaveLength(1);

    held[0]?.resolve(rollupOf(2, 0));
    await loading;
    expect(health.connectors[0]?.status).toBe('pass');

    await vi.advanceTimersByTimeAsync(LATER);
    expect(held).toHaveLength(2);
    held[1]?.resolve(rollupOf(1, 1));
    await vi.advanceTimersByTimeAsync(0);

    expect(health.connectors[0]?.status).toBe('degraded');
  });

  it('keeps updating while events come faster than the server answers', async () => {
    // Each read takes a second and a half, and a printer flaps every second.
    let reads = 0;
    const client: HealthClient = {
      getReadiness: () => Promise.resolve(report),
      getConnectorHealth: () => {
        reads += 1;
        const answer = rollupOf(reads, 0);

        return new Promise((resolve) => {
          setTimeout(() => {
            resolve({ items: [answer] });
          }, 1500);
        });
      },
    };
    const { fleet, emit } = fakeFleet();
    const health = new ServerHealth(client);

    const loading = health.load();
    await vi.advanceTimersByTimeAsync(1500);
    await loading;
    health.watch(fleet);
    expect(health.connectors[0]?.total).toBe(1);

    for (let second = 0; second < 10; second += 1) {
      emit(eventOf('com.prusa.connect.device.presence.changed'));
      await vi.advanceTimersByTimeAsync(1000);
    }

    expect(health.connectors[0]?.total).toBeGreaterThan(2);
  });

  it.each([
    [
      'answers',
      (read: { resolve: (r: ConnectorRollup) => void }) => {
        read.resolve(rollupOf(0, 1));
      },
    ],
    [
      'fails',
      (read: { reject: (reason: unknown) => void }) => {
        read.reject(new Error('the server did not answer'));
      },
    ],
  ] as const)(
    'records nothing for a person who signed out while a read was out, when it %s',
    async (_how, settle) => {
      const { client, held } = heldClientOf(rollupOf(1, 0));
      const { fleet, emit } = fakeFleet();
      const health = new ServerHealth(client);

      await health.load();
      health.watch(fleet);
      emit(eventOf('com.prusa.connect.device.departed'));
      await vi.advanceTimersByTimeAsync(LATER);
      expect(held).toHaveLength(1);

      health.reset();
      const read = held[0];
      if (read !== undefined) settle(read);
      await vi.advanceTimersByTimeAsync(0);

      expect(health.connectors).toEqual([]);
      expect(health.connectorsError).toBeUndefined();
    },
  );
});
