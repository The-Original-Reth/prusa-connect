<script lang="ts">
  import type { PairedCamera } from './api';
  import { held } from './held';
  import { capacity, storageOf, storageReading } from './storage';
  let { paired }: { paired: PairedCamera } = $props();
  const { t } = held();
  const storage = $derived(storageOf(paired));
  const size = (mb: number | undefined): string =>
    mb === undefined ? '—' : capacity(mb, t);
  const reading = $derived.by(() => {
    const read = storageReading(paired);
    return 'key' in read ? t(read.key) : read.reported;
  });
</script>

<div class="flex flex-col gap-4" data-part="camera-storage">
  <p class="text-sm text-muted-foreground">
    {reading}
  </p>
  {#if storage.card?.detected}
    <div class="flex items-baseline justify-between gap-3">
      <span class="text-sm text-muted-foreground">{t('buddy3d.sdFree')}</span>
      <strong
        class={[
          'text-xl font-semibold tabular-nums',
          storage.low && 'text-destructive',
        ]}>{size(storage.free)}</strong
      >
    </div>
    {#if storage.percent !== undefined}
      <progress
        class="h-2 w-full accent-control-on"
        value={storage.percent}
        max="100"
        aria-label={t('buddy3d.storageUsedPercent', {
          percent: storage.percent,
        })}
      ></progress>
    {/if}
    <dl class="grid grid-cols-2 gap-3 text-sm">
      <dt class="text-muted-foreground">{t('buddy3d.sdUsed')}</dt>
      <dd class={['text-end tabular-nums', storage.low && 'text-destructive']}>
        {size(storage.used)}
      </dd>
      <dt class="text-muted-foreground">{t('buddy3d.sdSize')}</dt>
      <dd class="text-end tabular-nums">{size(storage.total)}</dd>
    </dl>
  {/if}
</div>
