<!--
  This product's printers page. Where the home is one printer's page, the bare
  address has no list and sends the reader to that printer once, on entry. A
  reader already on the list stays there, even when the count falls to two. An
  address with a query, such as the retired list or a tag, keeps the list.
  Until the shape is known the list draws its own loading state.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { printerHref } from '@prusa/connect-ui/shell';

  import { homePrinterIn, homeShapeOf } from '../home';
  import type { AppContext } from '../screens';
  import PrintersList from './printers-list.svelte';

  let { ctx }: { ctx: AppContext } = $props();

  $effect(() => {
    void ctx.fleet.load();
  });

  // Decided once, the first time the shape is known on this visit.
  let entered = $state<'list' | 'printer' | undefined>(undefined);

  $effect(() => {
    const shape = homeShapeOf(ctx);
    if (shape === undefined || untrack(() => entered) !== undefined) return;

    const bare = [...new URLSearchParams(ctx.search).keys()].length === 0;
    const printer =
      shape === 'personal' && bare ? homePrinterIn(ctx) : undefined;
    entered = printer === undefined ? 'list' : 'printer';
    if (printer !== undefined) ctx.go(printerHref(printer), { replace: true });
  });
</script>

{#if entered !== 'printer'}
  <PrintersList {ctx} />
{/if}
