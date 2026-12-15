<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { ApiError } from '@prusa/connect';

  import { device } from '../../../test/devices';
  import {
    FractalPrinters,
    type FractalPrintersClient,
  } from '../../stores/fractal-printers.svelte';
  import type { SharedEntry } from '../../stores/fractal-stores.svelte';
  import SharedPrintDialog from './shared-print-dialog.svelte';

  const { Story } = defineMeta({
    title: 'Parts/Fractal/Print A Shared File',
    component: SharedPrintDialog,
  });

  const HERE = 'hq/brno';

  type Status = 'OK' | 'STALE';

  const printerOf = (
    node: string,
    state: string,
    model: string,
    status: Status = 'OK',
  ) => [
    {
      node,
      interface: 'Printer1',
      instance: '1',
      status,
      updated_at: 1_793_700_000_000,
      props: { state },
    },
    {
      node,
      interface: 'Device1',
      instance: '1',
      status,
      updated_at: 1_793_700_000_000,
      props: { model, serialNumber: 'SN-10589' },
    },
  ];

  const refusal = new ApiError(403, {
    type: 'about:blank',
    status: 403,
    code: 'core.authz/FORBIDDEN',
    title: 'refused',
    detail: 'this person may not read the link',
    params: {},
    retryable: false,
  });

  const over = (
    list: FractalPrintersClient['listFractalInterfaces'],
  ): FractalPrinters => {
    const printers = new FractalPrinters({
      listFractalInterfaces: list,
      callFractalMethod: ({ path }) => Promise.resolve({ node: path.path }),
    });
    void printers.load(HERE);

    return printers;
  };

  const holding = (items: ReturnType<typeof printerOf>): FractalPrinters =>
    over(() =>
      Promise.resolve({
        node: HERE,
        items,
        total: items.length,
        truncated: false,
      }),
    );

  const file: SharedEntry = {
    store: {
      node: 'hq',
      instance: 'local',
      root: 'root',
      staleSince: undefined,
    },
    path: 'projects/benchy.bgcode',
    name: 'benchy.bgcode',
    folder: false,
    size: 2_411_724,
    identity: 'sha256:x3AP',
  };

  const devices = [
    device({ id: 'a', name: 'Anna', state: { '/state': 'READY' } }),
    device({ id: 'b', name: 'Bob', state: { '/state': 'IDLE' } }),
  ];

  const shut = (): void => undefined;
</script>

<!--
  Omitted Sent: the dialog closes, and the toast is the Toaster's own story.
  Omitted Refused Print: it shows after a press of Print, and FaultAlert has
  its own story.
-->

<Story name="Printers Of Two Servers" asChild>
  <SharedPrintDialog
    open
    onOpenChange={shut}
    {file}
    here={HERE}
    {devices}
    printers={holding([
      ...printerOf(`${HERE}/a`, 'READY', 'MK4'),
      ...printerOf(`${HERE}/b`, 'BLOCKED', 'MK4'),
      ...printerOf(`${HERE}/zabovresky/c`, 'READY', 'XL'),
      ...printerOf(`${HERE}/zabovresky/d`, 'PRINTING', 'CORE One'),
      ...printerOf(`${HERE}/zabovresky/e`, 'READY', 'MK4', 'STALE'),
    ])}
  />
</Story>

<Story name="No Printer Ready" asChild>
  <SharedPrintDialog
    open
    onOpenChange={shut}
    {file}
    here={HERE}
    printers={holding(printerOf(`${HERE}/zabovresky/d`, 'PRINTING', 'XL'))}
  />
</Story>

<Story name="Empty" asChild>
  <SharedPrintDialog
    open
    onOpenChange={shut}
    {file}
    here={HERE}
    printers={holding([])}
  />
</Story>

<Story name="Loading" asChild>
  <SharedPrintDialog
    open
    onOpenChange={shut}
    {file}
    here={HERE}
    printers={over(() => new Promise(() => undefined))}
  />
</Story>

<Story name="Refused" asChild>
  <SharedPrintDialog
    open
    onOpenChange={shut}
    {file}
    here={HERE}
    printers={over(() => Promise.reject(refusal))}
  />
</Story>
