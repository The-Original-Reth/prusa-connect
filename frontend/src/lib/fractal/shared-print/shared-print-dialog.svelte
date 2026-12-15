<!--
  Print one file another server shares on the printers a person ticks. It is
  the print dialog of this server's own storage, for a file this server does
  not hold: the printers are the nodes below in the Fractal tree, and the
  print is a PrintFile call on each.
-->
<script lang="ts">
  import FileCode2Icon from '@lucide/svelte/icons/file-code-2';
  import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
  import {
    PRINTER_STATE_LABEL_KEY,
    printerStateOf,
    STATE_PATH,
    type Device,
  } from '@prusa/connect-ui/domain';
  import {
    describeFault,
    formatDateTime,
    translateFor,
    type FaultText,
  } from '@prusa/connect-ui/i18n';
  import {
    Badge,
    Button,
    Dialog,
    DIALOG_BODY,
    DIALOG_SCROLLS,
    DialogClose,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
    FaultAlert,
    FileThumbnail,
    Label,
    ListingSkeleton,
    PrinterGlyphIcon,
    SelectCheckbox,
    Selection,
    toast,
  } from '@prusa/connect-ui/primitives';
  import { stateBadgeVariant } from '@prusa/connect-ui/shell';
  import { onDestroy, untrack } from 'svelte';

  import { APP_NAMESPACE } from '../../i18n';
  import {
    CallRefused,
    type FractalPrinters,
  } from '../../stores/fractal-printers.svelte';
  import type { SharedEntry } from '../../stores/fractal-stores.svelte';
  import {
    administeredOf,
    sharedPrintTargetsOf,
    type SharedPrintTarget,
  } from './targets';

  let {
    open,
    onOpenChange,
    file,
    here,
    printers,
    devices = [],
  }: {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    /** The file to print. Absent keeps the dialog shut. */
    file: SharedEntry | undefined;
    /** This server's own place in the tree. */
    here: string;
    printers: FractalPrinters;
    /** The devices of this server, for the names and states of its printers. */
    devices?: readonly Device[] | undefined;
  } = $props();

  const t = translateFor(APP_NAMESPACE);

  // What the node of a printer answers a print it does not start with.
  const REFUSED: Record<string, string> = {
    '0x2011': 'app.fractal.print.refused.notAllowed',
    '0x2012': 'app.fractal.print.refused.byPrinter',
    '0x2013': 'app.fractal.print.refused.notReady',
  };

  const uid = $props.id();

  let busy = $state(false);

  // The word of the Fractal vocabulary the core has no state for: a person
  // has to act at the printer before a print can start.
  const BLOCKED = 'BLOCKED';

  /** The printers the last send did not start, each with why. */
  let failures = $state.raw<{ node: string; name: string; fault: FaultText }[]>(
    [],
  );

  // The file the send on its way, or the last one, was for.
  let sentFor: string | undefined;

  // The dialog's own memory of whether it was open, and of whether this
  // opening already ticked the one printer that can print.
  let opened = false;
  let picked = $state(false);

  // The file last asked for. It stays while the dialog closes, so the closing
  // dialog does not redraw as one with no file.
  let shown = $state.raw<SharedEntry | undefined>(undefined);

  const wordOf = (value: unknown): string =>
    typeof value === 'string' ? value : '';

  const own = $derived(
    new Map(
      devices.map((device) => [
        device.id,
        {
          name: device.name || device.id,
          state: wordOf(device.state[STATE_PATH]),
          operable: device.actions?.includes('operate') ?? false,
        },
      ]),
    ),
  );

  const targets = $derived(
    shown === undefined
      ? []
      : sharedPrintTargetsOf(printers.printers, shown.store.node, here, own),
  );

  // The printers that were idle when they were ticked. Marking a printer
  // ready says its bed is clear, so a tick given while the printer was ready
  // does not carry over when it turns idle.
  // Nothing draws the set itself: the button reads it through the selection.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const tickedIdle = new Set<string>();
  let ticked: readonly string[] = [];

  const chosen = new Selection<string>({
    rows: () => targets.map((row) => row.node),
    onchange: (keys) => {
      // A range of a shift-click reaches over a blocked printer.
      const blocked = keys.filter(
        (node) =>
          !ticked.includes(node) &&
          targets.find((row) => row.node === node)?.ready !== true,
      );
      if (blocked.length > 0) {
        chosen.set(blocked, false);

        return;
      }

      for (const node of keys) {
        if (ticked.includes(node)) continue;
        if (targets.find((row) => row.node === node)?.markReady === true) {
          tickedIdle.add(node);
        }
      }
      for (const node of tickedIdle) {
        if (!keys.includes(node)) tickedIdle.delete(node);
      }
      ticked = keys;
    },
  });

  const idOf = (row: SharedPrintTarget): string =>
    row.node.slice(here.length + 1);

  // A print on such a printer writes the grant first, which the person on
  // the page may do because they administer it.
  const grants = (row: SharedPrintTarget): boolean =>
    row.own && printers.lacks(idOf(row));

  const loadFault = $derived(
    printers.error === undefined ? undefined : describeFault(printers.error),
  );

  // A printer that stops being ready stays ticked, so the button reads this.
  // Nothing is sent to a list the reader cannot see.
  const sendable = $derived(
    loadFault === undefined
      ? targets.filter(
          (row) =>
            row.ready &&
            chosen.has(row.node) &&
            (!row.markReady || tickedIdle.has(row.node)),
        )
      : [],
  );

  const faultOf = (thrown: unknown): FaultText => {
    const fault = describeFault(thrown);
    const key =
      thrown instanceof CallRefused ? REFUSED[thrown.code] : undefined;

    return key === undefined
      ? fault
      : {
          ...fault,
          title: t(key),
          detail: thrown instanceof Error ? thrown.message : undefined,
        };
  };

  const reasonOf = (row: SharedPrintTarget): string => {
    if (row.reason === 'stale') {
      return t('app.fractal.print.reason.stale', {
        time: formatDateTime(row.staleSince ?? 0),
      });
    }
    if (row.reason === 'notAllowed') {
      return t('app.fractal.print.reason.notAllowed');
    }
    if (row.reason === 'notReady') {
      return t('app.fractal.print.reason.notReady');
    }
    if (row.reason === 'busy') return t('app.fractal.print.reason.busy');

    return row.markReady ? t('app.fractal.print.willMarkReady') : '';
  };

  const keyOf = (entry: SharedEntry): string =>
    `${entry.store.node}|${entry.store.instance}|${entry.path}`;

  // Each opening starts with no failure shown and nothing ticked. A send
  // still on its way keeps its place, so a reopened dialog sends no second
  // print beside it.
  $effect(() => {
    if (open === opened) return;
    opened = open;
    if (!open) return;

    untrack(() => {
      const again = busy && file !== undefined && keyOf(file) === sentFor;
      shown = file;
      picked = false;
      if (again) return;
      failures = [];
      chosen.clear();
    });
  });

  // The one printer that can print is ticked once for each opening, when a
  // read of that opening answered with a printer and no send is on its way.
  // A person who unticks it keeps it unticked.
  $effect(() => {
    const answered =
      printers.loaded && !printers.loading && printers.error === undefined;
    if (!open || picked || busy || !answered || targets.length === 0) {
      return;
    }

    untrack(() => {
      picked = true;
      if (chosen.count === 0) pickTheOnlyOne();
    });
  });

  // A page that goes away mid-send still gets the answer said in a toast.
  onDestroy(() => {
    opened = false;
  });

  const shut = (next: boolean): void => {
    if (!next && !busy) failures = [];
    onOpenChange(next);
  };

  // A printer that would be marked ready is never ticked for the person:
  // marking it says its bed is clear, which only they can know. Neither is
  // one whose print lets the link operate it, which only they may decide.
  const pickTheOnlyOne = (): void => {
    const ready = targets.filter((row) => row.ready);
    if (
      ready.length === 1 &&
      ready[0]?.markReady === false &&
      !grants(ready[0])
    ) {
      chosen.set([ready[0].node], true);
    }
  };

  const refresh = (): void => {
    void printers.load(here, administeredOf(devices));
  };

  // The grant comes first, so the print is not refused for the lack of it.
  const sendOne = async (
    row: SharedPrintTarget,
    sending: SharedEntry,
  ): Promise<unknown> => {
    if (grants(row)) {
      try {
        await printers.allow(idOf(row));
      } catch (thrown) {
        return thrown;
      }
    }

    return printers.print(row.node, sending, row.markReady, row.own);
  };

  const send = async (): Promise<void> => {
    const sending = shown;
    const rows = sendable;
    if (sending === undefined || rows.length === 0 || busy) return;

    busy = true;
    sentFor = keyOf(sending);
    failures = [];
    const answers = await Promise.all(
      rows.map(async (row) => ({
        row,
        thrown: await sendOne(row, sending),
      })),
    );
    busy = false;

    const started = answers.filter((one) => one.thrown === undefined);
    const refused = answers.length - started.length;
    if (started.length > 0) {
      toast.success(t('app.fractal.print.sent', { count: started.length }));
    }
    // What the printers do now is not what the list was read with.
    if (opened) refresh();
    // A dialog that closed, or that opened again for another file, is not
    // the one this answer belongs to. The answer is said and nothing more.
    if (!opened || shown === undefined || keyOf(shown) !== sentFor) {
      if (refused > 0) {
        toast.error(t('app.fractal.print.refusedCount', { count: refused }));
      }

      return;
    }

    chosen.set(
      started.map((one) => one.row.node),
      false,
    );
    if (refused === 0) {
      shut(false);

      return;
    }
    failures = answers
      .filter((one) => one.thrown !== undefined)
      .map((one) => ({
        node: one.row.node,
        name: one.row.name,
        fault: faultOf(one.thrown),
      }));
  };
</script>

<Dialog {open} onOpenChange={shut}>
  <DialogContent class={DIALOG_SCROLLS}>
    <DialogHeader>
      <DialogTitle>{t('app.fractal.print.title')}</DialogTitle>
      <DialogDescription>
        {t('app.fractal.print.note', { name: shown?.name ?? '' })}
      </DialogDescription>
    </DialogHeader>

    <div data-slot="dialog-body" class={['flex flex-col gap-4', DIALOG_BODY]}>
      {#if shown}
        <div class="flex items-start gap-3">
          <FileThumbnail name={shown.name} glyph={FileCode2Icon} />
          <div class="flex min-w-0 flex-1 flex-col gap-0.5">
            <span class="font-mono text-sm break-all">{shown.name}</span>
            <span class="truncate font-mono text-xs text-muted-foreground">
              {shown.store.node} · {shown.store.instance}
            </span>
          </div>
        </div>
      {/if}

      {#each failures as failure (failure.node)}
        <div class="flex flex-col gap-1">
          <span class="text-sm font-medium">{failure.name}</span>
          <FaultAlert fault={failure.fault} />
        </div>
      {/each}

      <div class="flex items-center justify-between gap-2">
        <span class="text-sm font-medium">{t('app.fractal.print.choice')}</span>
        <Button
          variant="ghost"
          size="sm"
          disabled={printers.loading}
          aria-busy={printers.loading}
          onclick={refresh}
        >
          <RefreshCwIcon aria-hidden="true" />
          {t('app.fractal.print.refresh')}
        </Button>
      </div>

      {#if !printers.loaded}
        <ListingSkeleton label={t('app.fractal.print.loading')} rows={2} />
      {:else if loadFault !== undefined}
        <FaultAlert fault={loadFault} />
      {:else if targets.length === 0}
        <p class="text-sm text-muted-foreground">
          {t('app.fractal.print.none', { node: shown?.store.node ?? '' })}
        </p>
      {:else}
        {#if !targets.some((row) => row.ready)}
          <p class="text-sm text-muted-foreground">
            {t('app.fractal.print.noneReady')}
          </p>
        {/if}
        <div
          role="group"
          aria-label={t('app.fractal.print.choice')}
          class="flex flex-col gap-1"
        >
          {#each targets as row (row.node)}
            {@const id = `${uid}-${row.node}`}
            {@const reason = reasonOf(row)}
            <div
              class={[
                'relative flex items-center gap-3 rounded-sm p-2',
                row.ready ? 'hover:bg-accent' : 'opacity-60',
              ]}
              data-state={row.reason}
            >
              <SelectCheckbox
                {id}
                class="relative z-10"
                selection={chosen}
                key={row.node}
                label={row.name}
                disabled={!row.ready}
              />
              <div class="flex min-w-0 flex-1 flex-col gap-0.5">
                <span class="flex min-w-0 items-center gap-2">
                  <PrinterGlyphIcon
                    aria-hidden="true"
                    class="size-4 shrink-0"
                  />
                  <Label
                    for={id}
                    class="min-w-0 cursor-pointer after:absolute after:inset-0"
                  >
                    <span class="min-w-0 truncate">{row.name}</span>
                  </Label>
                  <Badge
                    variant={stateBadgeVariant(
                      printerStateOf(
                        row.state === BLOCKED ? 'ATTENTION' : row.state,
                      ),
                    )}
                    class="ms-auto shrink-0"
                  >
                    {row.state === BLOCKED
                      ? t('app.fractal.print.state.blocked')
                      : t(PRINTER_STATE_LABEL_KEY[printerStateOf(row.state)])}
                  </Badge>
                </span>
                <span class="truncate font-mono text-xs text-muted-foreground">
                  {row.node}
                </span>
                {#if reason !== ''}
                  <span class="text-xs text-muted-foreground">{reason}</span>
                {/if}
                {#if row.ready && grants(row)}
                  <span class="text-xs text-muted-foreground">
                    {t('app.fractal.print.willAllow')}
                  </span>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <DialogFooter>
      <DialogClose>
        {#snippet child({ props }: { props: Record<string, unknown> })}
          <Button {...props} variant="secondary">
            {t('primitives.cancel')}
          </Button>
        {/snippet}
      </DialogClose>
      <Button
        disabled={busy || sendable.length === 0}
        aria-busy={busy}
        onclick={() => {
          void send();
        }}
      >
        {busy ? t('app.fractal.print.sending') : t('app.fractal.print.send')}
      </Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
