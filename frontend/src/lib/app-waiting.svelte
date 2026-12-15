<!--
  What an app other than PrusaSlicer shows while it signs the person in. It is
  the slicer's waiting screen with texts that name no slicer
  (ADR-20261125-x5c rule 7).
-->
<script lang="ts">
  import { translateFor } from '@prusa/connect-ui/i18n';
  import { EmptyState, Spinner } from '@prusa/connect-ui/primitives';

  import { APP_NAMESPACE } from './i18n';

  let { stale = false }: { stale?: boolean } = $props();

  const t = translateFor(APP_NAMESPACE);
</script>

{#if stale}
  <div data-part="app-stale">
    <EmptyState
      headingLevel="h1"
      heading={t('app.host.stale.heading')}
      description={t('app.host.stale.note')}
    />
  </div>
{:else}
  <div data-part="app-waiting" role="status" aria-busy="true">
    <EmptyState
      headingLevel="h1"
      heading={t('app.host.waiting.heading')}
      description={t('app.host.waiting.note')}
    >
      {#snippet action()}
        <Spinner size="lg" tone="muted" />
      {/snippet}
    </EmptyState>
  </div>
{/if}
