// This server's health, for the Server room in Settings. The two reads are
// independent: the readiness route takes no credential, the connector rollup
// takes the caller's view of the printers. Each fails on its own, so each
// keeps its own fault.
import type { EventType } from '@prusa/connect';

import { type DataFault, faultOf } from './fault';
import { FLEET_EVENTS, type Fleet, withdrawnOriginOf } from './fleet.svelte';
import {
  type ConnectorRollup,
  type HealthClient,
  readConnectorHealth,
  type ReadinessReport,
  readReadiness,
} from './services/health';

/** What `watch` reads of a fleet. */
export type ServerHealthFleet = Pick<Fleet, 'subscribe'>;

/**
 * The events after which the printers behind a connector may stand
 * differently. They are the events that change a row on the Printers page,
 * as the rollup counts and names the same printers: one arrived, went away,
 * came back, was renamed or retired, or the stream lost events that may have
 * said so. A link reading changes none of what the rollup reports.
 */
const PRINTER_EVENTS: readonly EventType[] = FLEET_EVENTS.filter(
  (type) => type !== 'com.prusa.connect.device.link.changed',
);

/**
 * How long after an event the connectors are read again. The server folds a
 * bouncing link into one event a second for each printer, and this folds the
 * printers together, so a burst is one read.
 */
const REREAD_DELAY_MS = 1000;

/** A shared store, so a class (svelte-5.md). */
export class ServerHealth {
  readonly #client: HealthClient;

  #readiness = $state.raw<ReadinessReport | undefined>(undefined);
  #connectors = $state.raw<readonly ConnectorRollup[]>([]);
  #readinessError = $state<DataFault | undefined>(undefined);
  #connectorsError = $state<DataFault | undefined>(undefined);
  #loading = $state(false);
  #loaded = $state(false);
  #flight: Promise<void> | undefined;
  // Counts the resets. A read that started before a reset records nothing.
  #resets = 0;
  // The read of the connectors that an event is waiting to make.
  #pending: ReturnType<typeof setTimeout> | undefined;
  // The read of the connectors that is out. There is at most one, so the
  // answer that lands is the newest asked for, and a load or a sign-out that
  // replaces it aborts it.
  #connectorRead: AbortController | undefined;
  // An event came while a read of the connectors was out, so that answer may
  // already be old when it lands, and one more read follows it.
  #again = false;

  constructor(client: HealthClient) {
    this.#client = client;
  }

  /** Read-only by design: both answers are the server's (svelte-5.md). */
  get readiness(): ReadinessReport | undefined {
    return this.#readiness;
  }

  get connectors(): readonly ConnectorRollup[] {
    return this.#connectors;
  }

  get readinessError(): DataFault | undefined {
    return this.#readinessError;
  }

  get connectorsError(): DataFault | undefined {
    return this.#connectorsError;
  }

  get loading(): boolean {
    return this.#loading;
  }

  /** True once both reads have answered, with a report or a refusal. */
  get loaded(): boolean {
    return this.#loaded;
  }

  /** A second call while one read is in flight is given that read. */
  load(): Promise<void> {
    if (this.#flight) return this.#flight;

    const flight = this.#read().finally(() => {
      if (this.#flight === flight) this.#flight = undefined;
    });
    this.#flight = flight;

    return flight;
  }

  /**
   * Reads the connectors again whenever a printer arrives, goes away, comes
   * back or changes its record, or this person may no longer see one, so the
   * verdict and the printer list follow the fleet as the Printers page does.
   * The readiness is left alone: a printer does not change it. The returned
   * function stops listening and drops a read that was waiting.
   */
  watch(fleet: ServerHealthFleet): () => void {
    const stop = fleet.subscribe((event) => {
      if (
        PRINTER_EVENTS.includes(event.type) ||
        withdrawnOriginOf(event)?.kind === 'device'
      ) {
        this.#readSoon();
      }
    });

    return () => {
      stop();
      this.#drop();
    };
  }

  /** Forgets both answers, for a person who signed out. */
  reset(): void {
    this.#resets += 1;
    this.#drop();
    this.#connectorRead?.abort();
    this.#connectorRead = undefined;
    this.#flight = undefined;
    this.#readiness = undefined;
    this.#connectors = [];
    this.#readinessError = undefined;
    this.#connectorsError = undefined;
    this.#loading = false;
    this.#loaded = false;
  }

  async #read(): Promise<void> {
    const resets = this.#resets;
    this.#loading = true;

    const [readiness] = await Promise.allSettled([
      readReadiness(this.#client),
      this.#readConnectors(),
    ]);
    if (resets !== this.#resets) return;

    if (readiness.status === 'fulfilled') {
      this.#readiness = readiness.value;
      this.#readinessError = undefined;
    } else {
      this.#readinessError = faultOf(readiness.reason);
    }

    this.#loading = false;
    this.#loaded = true;
  }

  // The first event starts the wait, and the ones inside it are the same read.
  // An event during the first load still counts, as that load's answer may be
  // older than the event. Before any load there is nothing to bring up to
  // date: the load still to come reads the connectors anyway.
  #readSoon(): void {
    const unread = !this.#loaded && this.#flight === undefined;
    if (this.#pending !== undefined || unread) return;

    this.#pending = setTimeout(() => {
      this.#pending = undefined;
      // Replacing a read that is out would, with events coming faster than
      // the server answers, abort every read before it lands.
      if (this.#connectorRead === undefined) void this.#readConnectors();
      else this.#again = true;
    }, REREAD_DELAY_MS);
  }

  #drop(): void {
    this.#again = false;
    if (this.#pending === undefined) return;

    clearTimeout(this.#pending);
    this.#pending = undefined;
  }

  async #readConnectors(): Promise<void> {
    this.#connectorRead?.abort();
    const read = new AbortController();
    this.#connectorRead = read;

    try {
      const rollups = await readConnectorHealth(this.#client, read.signal);
      if (read.signal.aborted) return;

      this.#connectors = rollups;
      this.#connectorsError = undefined;
    } catch (thrown) {
      if (read.signal.aborted) return;

      this.#connectorsError = faultOf(thrown);
    } finally {
      if (this.#connectorRead === read) {
        this.#connectorRead = undefined;
        if (this.#again) {
          this.#again = false;
          this.#readSoon();
        }
      }
    }
  }
}
