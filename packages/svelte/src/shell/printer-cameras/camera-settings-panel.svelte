<script lang="ts">
  import type { Snippet } from 'svelte';
  import { t } from '../../i18n';
  import { Button } from '../../primitives';
  import XIcon from '@lucide/svelte/icons/x';

  let {
    open = $bindable(false),
    title,
    description,
    children,
    metadata,
  }: {
    open?: boolean;
    title: string;
    description?: string | undefined;
    children?: Snippet;
    metadata?: Snippet;
  } = $props();
  const titleId = $props.id();
  const descriptionId = `${titleId}-description`;
  let panel: HTMLElement | undefined = $state();
  let opener: HTMLElement | undefined;
  const close = (): void => {
    open = false;
    opener?.focus();
  };
  $effect(() => {
    if (!open || panel === undefined) return;
    opener =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : undefined;
    panel.focus();
  });
</script>

{#if open}
  <div
    bind:this={panel}
    data-camera-settings=""
    class="camera-settings pointer-events-auto flex flex-col overflow-hidden rounded-md border border-border bg-background/95 shadow-lg outline-none"
    role="dialog"
    aria-modal="false"
    aria-labelledby={titleId}
    aria-describedby={description ? descriptionId : undefined}
    tabindex="-1"
    onkeydown={(event) => {
      if (event.key === 'Escape' && !event.defaultPrevented) {
        event.stopPropagation();
        close();
      }
    }}
  >
    <header
      class="flex shrink-0 flex-col gap-4 border-b border-border/60 px-6 py-4"
    >
      <div class="flex items-start justify-between gap-4">
        <div class="flex min-w-0 flex-col gap-2 py-1">
          <h3 id={titleId} class="text-base font-semibold">{title}</h3>
          {#if description}<p
              id={descriptionId}
              data-camera-description=""
              class="text-xs leading-relaxed break-words whitespace-pre-line text-muted-foreground"
            >
              {description}
            </p>{/if}
        </div>
        <Button
          variant="ghost"
          size="icon-lg"
          class="min-h-touch-target min-w-touch-target"
          label={t('primitives.close')}
          onclick={close}><XIcon class="size-4" aria-hidden="true" /></Button
        >
      </div>
      {@render metadata?.()}
    </header>
    <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain p-6">
      {@render children?.()}
    </div>
  </div>
{/if}

<style>
  .camera-settings {
    position: absolute;
    inset-inline-end: calc(var(--spacing) * 3);
    inset-block: calc(var(--spacing) * 3);
    z-index: 30;
    inline-size: min(
      var(--container-camera-settings),
      calc(100% - var(--spacing) * 6)
    );
  }
  @container camera (width < 48rem) {
    .camera-settings {
      inset-block-start: calc(100% + var(--spacing) * 3);
      inset-block-end: auto;
      inset-inline-start: calc(var(--spacing) * 3);
      inline-size: calc(100% - var(--spacing) * 6);
      block-size: min(var(--spacing-camera-settings-panel), 80dvh);
    }
  }
</style>
