// The printers below this server in the Fractal tree, and the print of a
// shared file on one of them. A printer is a node of its own under its
// server, read through the Fractal module's own routes.
import type { PrusaConnect } from '@prusa/connect';
import type { components, Operations } from 'fractal-client';

type Interface = components['schemas']['Interface'];

/** What this store needs of the module's client, so a test hands in a fake. */
export type FractalPrintersClient = Pick<
  Operations,
  'listFractalInterfaces' | 'callFractalMethod'
>;

/** What lets the link operate a printer: the grants of the core. */
export interface LinkGrants {
  listGrants(request: {
    path: Parameters<PrusaConnect['listGrants']>[0]['path'];
  }): Promise<{ items?: { relation: string; subject: string }[] | null }>;
  writeGrant(
    request: Parameters<PrusaConnect['writeGrant']>[0],
  ): Promise<unknown>;
}

// The name the core knows the Fractal link of this server by.
// shortcut: the link is installed as fractal, read the name from the links of the core when a server can install it under another
const LINK = 'sink:fractal';
const OPERATOR = 'operator';

const PRINTER = 'Printer1';
const DEVICE = 'Device1';
// Printer1 has one instance on the node of a printer.
const INSTANCE = '1';
const PAGE = 500;

// The node of a printer takes PrintFile once it heard the printer say READY,
// which is a moment after the printer became ready. So the print for a
// printer that just became ready is asked again a few times while the answer
// is this code.
const NOT_READY = '0x2013';
const READY_TRIES = 5;
const READY_WAIT_MS = 400;

const pause = (ms: number): Promise<void> =>
  new Promise((resolve) => {
    setTimeout(resolve, ms);
  });

/** One printer below this server, as this server last heard of it. */
export interface SharedPrinter {
  /** Its place in the tree, such as hq/brno/0190a1b2. */
  readonly node: string;
  /** The identifier its own server gave it, which is the last part of its place. */
  readonly id: string;
  readonly model: string;
  readonly serial: string;
  /** The state of the Fractal vocabulary, such as READY or BLOCKED. */
  readonly state: string;
  /** When it was last heard from, set only while its report may be out of date. */
  readonly staleSince: number | undefined;
}

/** The file to print: what names its bytes, and the name it is shown under. */
export interface SharedFile {
  readonly identity: string;
  readonly name: string;
}

/** A call the node of the printer answered with an error code of the protocol. */
export class CallRefused extends Error {
  /** The error code as the protocol writes it, such as 0x2013. */
  readonly code: string;

  constructor(code: number, message: string) {
    super(message);
    this.code = `0x${code.toString(16).toUpperCase().padStart(4, '0')}`;
  }
}

/**
 * The fractal URL of a file. A name is escaped down to the unreserved set,
 * which encodeURIComponent leaves five characters short of.
 */
export const fractalUrlOf = (file: SharedFile): string =>
  `fractal:///${file.identity}?name=${encodeURIComponent(file.name).replace(
    /[!'()*]/g,
    (one) => `%${one.charCodeAt(0).toString(16).toUpperCase()}`,
  )}`;

const text = (value: unknown): string =>
  typeof value === 'string' ? value : '';

const printersOf = (items: readonly Interface[]): SharedPrinter[] => {
  const devices = new Map(
    items
      .filter((item) => item.interface === DEVICE)
      .map((item) => [item.node, item.props]),
  );

  return items
    .filter((item) => item.interface === PRINTER)
    .map((item) => ({
      node: item.node,
      id: item.node.slice(item.node.lastIndexOf('/') + 1),
      model: text(devices.get(item.node)?.model),
      serial: text(devices.get(item.node)?.serialNumber),
      state: text(item.props?.state),
      staleSince: item.status === 'STALE' ? item.updated_at : undefined,
    }));
};

export class FractalPrinters {
  readonly #client: FractalPrintersClient;
  readonly #wait: (ms: number) => Promise<void>;
  readonly #grants: LinkGrants | undefined;
  // The server owns the list, so it is replaced whole.
  #printers = $state.raw<readonly SharedPrinter[]>([]);
  #loading = $state(false);
  #loaded = $state(false);
  #error = $state<unknown>(undefined);
  // The printers of this server the link may not operate, as the last read
  // found them.
  #lacking = $state.raw<readonly string[]>([]);
  // One flight per piece of data.
  #flight: Promise<void> | undefined;
  // Counts the resets. A read that started before a reset records nothing.
  #resets = 0;

  /**
   * A test hands in its own wait, so it does not sit out the real one.
   * Without the grants of the core no page offers to let the link operate a
   * printer.
   */
  constructor(
    client: FractalPrintersClient,
    wait: (ms: number) => Promise<void> = pause,
    grants?: LinkGrants,
  ) {
    this.#client = client;
    this.#wait = wait;
    this.#grants = grants;
  }

  /** Whether this store can write the grant allow writes. */
  get canAllow(): boolean {
    return this.#grants !== undefined;
  }

  /**
   * Whether the last read found that the Fractal link may not operate this
   * printer of this server. It is false for a printer the read did not ask
   * about.
   */
  lacks(device: string): boolean {
    return this.#lacking.includes(device);
  }

  /**
   * Lets the Fractal link operate one printer of this server. The person on
   * the page writes the grant, so the core decides whether they may.
   */
  async allow(device: string): Promise<void> {
    await this.#grants?.writeGrant({
      path: { object_type: 'device', object_id: device },
      body: { relation: OPERATOR, subject: LINK },
    });
    this.#lacking = this.#lacking.filter((id) => id !== device);
  }

  /** Every printer below this server. Read-only by design: the server owns it. */
  get printers(): readonly SharedPrinter[] {
    return this.#printers;
  }

  get loading(): boolean {
    return this.#loading;
  }

  /** True once a read has answered, whether it found printers or none. */
  get loaded(): boolean {
    return this.#loaded;
  }

  /** The last refusal of a read, as it was thrown. */
  get error(): unknown {
    return this.#error;
  }

  /**
   * Reads the printers below the server at this place in the tree. For each
   * printer of this server named in administered it also reads whether the
   * link may operate it, which only a person who administers it may ask.
   */
  load(node: string, administered: readonly string[] = []): Promise<void> {
    this.#flight ??= this.#read(node, administered).finally(() => {
      this.#flight = undefined;
    });

    return this.#flight;
  }

  /**
   * Prints a shared file on one printer, after marking the printer ready when
   * asked to. A patient print is asked again while the printer is answered as
   * not ready yet, which is for a printer that became ready a moment ago. It
   * answers undefined once the printer took the call, and otherwise what
   * refused it: a CallRefused of the printer, or what the server threw.
   */
  async print(
    node: string,
    file: SharedFile,
    markReady: boolean,
    patient = markReady,
  ): Promise<unknown> {
    try {
      if (markReady) await this.#call(node, 'SetReady', []);

      for (let left = patient ? READY_TRIES : 1; ; left--) {
        try {
          await this.#call(node, 'PrintFile', [fractalUrlOf(file)]);

          return undefined;
        } catch (thrown) {
          const early =
            thrown instanceof CallRefused && thrown.code === NOT_READY;
          if (!early || left <= 1) throw thrown;
        }
        await this.#wait(READY_WAIT_MS);
      }
    } catch (thrown) {
      return thrown;
    }
  }

  reset(): void {
    this.#resets++;
    this.#printers = [];
    this.#loading = false;
    this.#loaded = false;
    this.#error = undefined;
    this.#lacking = [];
    this.#flight = undefined;
  }

  async #call(node: string, method: string, params: unknown[]): Promise<void> {
    const answer = await this.#client.callFractalMethod({
      path: { path: node, interface: PRINTER, instance: INSTANCE, method },
      body: params,
    });
    if (answer.error !== undefined) {
      throw new CallRefused(answer.error.code, answer.error.message);
    }
  }

  // A printer whose grants cannot be read counts as one the link may operate.
  // The server then refuses the print, and the page shows that.
  async #lacks(devices: readonly string[]): Promise<string[]> {
    const grants = this.#grants;
    if (grants === undefined) return [];
    const lacking = await Promise.all(
      devices.map(async (device) => {
        try {
          const page = await grants.listGrants({
            path: { object_type: 'device', object_id: device },
          });
          const held = (page.items ?? []).some(
            (one) => one.relation === OPERATOR && one.subject === LINK,
          );

          return held ? undefined : device;
        } catch {
          return undefined;
        }
      }),
    );

    return lacking.filter((device) => device !== undefined);
  }

  async #read(node: string, administered: readonly string[]): Promise<void> {
    const resets = this.#resets;
    this.#loading = true;
    try {
      const items: Interface[] = [];
      let after: string | undefined;
      do {
        const answer = await this.#client.listFractalInterfaces({
          path: { path: node },
          query: { limit: PAGE, ...(after === undefined ? {} : { after }) },
        });
        items.push(...answer.items);
        after = answer.next;
      } while (after !== undefined);
      const lacking = await this.#lacks(administered);
      if (resets !== this.#resets) return;

      this.#printers = printersOf(items);
      this.#lacking = lacking;
      this.#error = undefined;
    } catch (thrown) {
      if (resets !== this.#resets) return;
      this.#error = thrown;
    } finally {
      if (resets === this.#resets) {
        this.#loading = false;
        this.#loaded = true;
      }
    }
  }
}
