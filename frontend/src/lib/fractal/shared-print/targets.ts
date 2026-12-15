// Which printers a shared file can be printed on, and why not on the others.
import type { SharedPrinter } from '../../stores/fractal-printers.svelte';

/** A printer of this server as the core knows it, by the identifier of its node. */
export interface OwnPrinter {
  readonly name: string;
  /** The word the core reports as its state, such as IDLE or PRINTING. */
  readonly state: string;
  /** Whether the person on the page may operate it. */
  readonly operable: boolean;
}

/**
 * The printers of this server the person on the page administers, by their
 * identifier. They are the ones whose grants that person may read and write.
 */
export const administeredOf = (
  devices: readonly {
    readonly id: string;
    readonly actions?: readonly string[] | null;
  }[],
): string[] =>
  devices
    .filter((device) => device.actions?.includes('administer') === true)
    .map((device) => device.id);

export type SharedPrintReason = 'stale' | 'notAllowed' | 'notReady' | 'busy';

/** One printer as the dialog draws it. */
export interface SharedPrintTarget {
  /** Its place in the tree, which is also what the dialog keys it by. */
  readonly node: string;
  /** The name this server gave it, or its model and serial number on another server. */
  readonly name: string;
  /**
   * The state to show: the word of the core for a printer of this server, and
   * the word of the Fractal vocabulary for a printer of another.
   */
  readonly state: string;
  /** True for a printer of this server, which the core answers for. */
  readonly own: boolean;
  readonly ready: boolean;
  /** True when the printer is marked ready before the print is sent. */
  readonly markReady: boolean;
  /** Why it cannot print now. Absent on a printer that can. */
  readonly reason: SharedPrintReason | undefined;
  readonly staleSince: number | undefined;
}

const READY = 'READY';
const IDLE = 'IDLE';
const BLOCKED = 'BLOCKED';

// A printer of another server that reports BLOCKED waits for a person to mark
// it ready. Any other printer that is not ready is at work or stopped.
const reasonOf = (
  ready: boolean,
  stale: boolean,
  allowed: boolean,
  waiting: boolean,
): SharedPrintReason | undefined => {
  if (ready) return undefined;
  if (stale) return 'stale';
  if (!allowed) return 'notAllowed';

  return waiting ? 'notReady' : 'busy';
};

/**
 * The printers that can reach a file, in the order of the tree, each graded
 * ready or not. This server knows a printer of its own by the core, which
 * hears of a change before the tree does, and a printer of another server by
 * its last report alone.
 */
export const sharedPrintTargetsOf = (
  printers: readonly SharedPrinter[],
  sharedBy: string,
  here: string,
  own: ReadonlyMap<string, OwnPrinter>,
): SharedPrintTarget[] =>
  printers
    .filter((printer) => printer.node.startsWith(`${sharedBy}/`))
    .map((printer) => {
      const mine =
        printer.node === `${here}/${printer.id}`
          ? own.get(printer.id)
          : undefined;
      const stale = printer.staleSince !== undefined;
      const allowed = mine?.operable !== false;
      const markReady = !stale && allowed && mine?.state === IDLE;
      const ready =
        !stale &&
        allowed &&
        (mine === undefined
          ? printer.state === READY
          : mine.state === READY || markReady);

      return {
        node: printer.node,
        name:
          mine?.name ??
          ([printer.model, printer.serial].filter(Boolean).join(' ') ||
            printer.id),
        state: mine?.state ?? printer.state,
        own: mine !== undefined,
        ready,
        markReady,
        reason: reasonOf(
          ready,
          stale,
          allowed,
          mine === undefined && printer.state === BLOCKED,
        ),
        staleSince: printer.staleSince,
      };
    });
