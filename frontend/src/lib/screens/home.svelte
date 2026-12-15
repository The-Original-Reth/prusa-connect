<!--
  Where this application opens. With the dashboard chosen, which is the
  default, the home page is the dashboard (ADR-20261008-sww rules 12 and 13).
  Otherwise the page decides between the fleet's list and the page of one
  printer, and then steps aside.
-->
<script lang="ts">
  import { printerHref } from '@prusa/connect-ui/shell';
  import { homeOn } from '@prusa/connect-ui/domain';

  import { homePrinterIn, homeShapeOf } from '../home';
  import { PATHS } from '../routes';
  import type { AppContext } from '../screens';
  import DashboardPage from './dashboard.svelte';

  let { ctx }: { ctx: AppContext } = $props();

  // The server says whether it keeps dashboards, so the page waits for that
  // answer before it draws one or moves on.
  const onDashboard = $derived(
    ctx.settings.asked &&
      homeOn(ctx.preferences.home, ctx.settings.dashboards) === 'dashboard',
  );

  const fleet = $derived(ctx.fleet);

  $effect(() => {
    void fleet.load();
  });

  // The app asks at sign-in. Asking here as well joins that request, and lets
  // the page stand on its own.
  $effect(() => {
    if (!ctx.settings.asked) void ctx.settings.read();
  });

  const wanted = $derived.by(() => {
    if (!ctx.settings.asked || onDashboard) return undefined;

    const shape = homeShapeOf(ctx);
    if (shape === undefined) return undefined;
    if (shape === 'fleet') return PATHS.printers;

    const printer = homePrinterIn(ctx);

    return printer === undefined ? PATHS.printers : printerHref(printer);
  });

  // The root takes no history entry, so the back button skips it.
  $effect(() => {
    if (wanted !== undefined) ctx.go(wanted, { replace: true });
  });
</script>

{#if onDashboard}
  <DashboardPage {ctx} />
{/if}
