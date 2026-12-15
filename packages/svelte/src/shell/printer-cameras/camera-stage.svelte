<script lang="ts">
  import { onDestroy, onMount, tick, type Snippet } from 'svelte';
  import {
    type Camera,
    type CameraDeclaration,
    type CameraDraft,
  } from '../../data';
  import { t, type FaultText } from '../../i18n';
  import {
    AspectRatio,
    Button,
    Dialog,
    DialogContent,
    DialogTitle,
    Popover,
    PopoverTrigger,
    PopoverContent,
  } from '../../primitives';
  import TriangleAlertIcon from '@lucide/svelte/icons/triangle-alert';
  import ExternalLinkIcon from '@lucide/svelte/icons/external-link';
  import XIcon from '@lucide/svelte/icons/x';
  import CameraSettingsPanel from './camera-settings-panel.svelte';
  import CameraPicture from './camera-picture.svelte';
  import { provideCameraTools } from './camera-tools.svelte';
  import CameraDetails from './camera-details.svelte';
  import type { CameraPictures, CameraWatch } from './types';
  import fullscreenIcon from './assets/slicer-fullscreen.svg';
  import settingsIcon from './assets/slicer-cog.svg';

  let {
    camera,
    overview = false,
    onOpenDetail,
    declared,
    deviceId,
    pictures,
    alt,
    watch,
    view,
    overlay,
    pushUrl,
    writable,
    busy,
    fault,
    onSave,
    playing = $bindable(false),
    shortcuts = false,
  }: {
    camera: Camera;
    overview?: boolean;
    onOpenDetail?: (() => void) | undefined;
    declared: CameraDeclaration | undefined;
    deviceId: string;
    pictures: CameraPictures;
    alt: string;
    watch?: CameraWatch | undefined;
    view?: Snippet<[Camera]> | undefined;
    /** The controls of the camera's module, drawn over the picture. */
    overlay?: Snippet<[Camera]> | undefined;
    pushUrl?: string | undefined;
    writable: boolean;
    busy: boolean;
    fault?: FaultText | undefined;
    onSave: (draft: CameraDraft) => void;
    playing?: boolean;
    /** F expands the camera and Space plays or stops it, as on a printer's page. */
    shortcuts?: boolean;
  } = $props();

  let stage: HTMLDivElement | undefined = $state();
  let expanded = $state(false);
  const tools = provideCameraTools(
    () => overview && !expanded,
    () =>
      stage
        ?.querySelector<HTMLButtonElement>('[data-camera-fullscreen]')
        ?.focus(),
  );
  // A module that reports an error of its own for a camera that is not
  // running has said why, so the core's general words are not added to it.
  const problems = $derived([
    ...(!camera.serving &&
    !tools.problems.some((problem) => problem.severity === 'error')
      ? [
          {
            id: 'unavailable',
            severity: 'error',
            message: t('printerCameras.problemUnavailable'),
          },
        ]
      : []),
    ...(camera.serving && tools.pictureFailed
      ? [
          {
            id: 'picture',
            severity: 'error',
            message: t('printerCameras.problemPicture'),
          },
        ]
      : []),
    ...(camera.serving && tools.liveFailed
      ? [
          {
            id: 'live',
            severity: 'error',
            message: t('printerCameras.problemLive'),
          },
        ]
      : []),
    ...tools.problems,
  ]);
  const hasError = $derived(
    problems.some((problem) => problem.severity === 'error'),
  );
  let fullscreenAvailable = $state(false);
  onMount(() => {
    fullscreenAvailable =
      document.fullscreenEnabled &&
      typeof stage?.requestFullscreen === 'function';
  });
  let settingsOpen = $state(false);
  onDestroy(() => {
    if (expanded && document.fullscreenElement === stage)
      void document.exitFullscreen();
  });
  // A settings panel left open in the workspace would stay open over the
  // small picture, which has no button to close it.
  const changeExpanded = (open: boolean): void => {
    expanded = open;
    if (!open) settingsOpen = false;
  };
  const restoreOverviewFocus = (event: Event): void => {
    event.preventDefault();
    void tick().then(() =>
      stage
        ?.querySelector<HTMLButtonElement>('[data-camera-fullscreen]')
        ?.focus(),
    );
  };
  // The physical key, so F still expands on a Czech or a Russian layout.
  const shortcutOf = (event: KeyboardEvent): 'expand' | 'play' | undefined => {
    if (
      event.defaultPrevented ||
      event.ctrlKey ||
      event.metaKey ||
      event.altKey
    )
      return undefined;
    const target = event.target instanceof Element ? event.target : null;
    if (target?.closest('input, textarea, select, [contenteditable="true"]'))
      return undefined;
    if (event.code === 'KeyF') return 'expand';
    // Space on a focused control presses that control.
    if (
      event.code === 'Space' &&
      !target?.closest(
        'button, a, summary, [role="button"], [role="slider"], [role="switch"], [role="checkbox"], [role="radio"], [role="option"], [role="menuitem"], [role="tab"]',
      )
    )
      return 'play';
    return undefined;
  };
  const togglePlayback = (within: Element): void => {
    within.querySelector<HTMLButtonElement>('[data-camera-playback]')?.click();
  };
  const workspaceKeydown = (event: KeyboardEvent): void => {
    if (!(event.currentTarget instanceof HTMLElement)) return;
    if (event.currentTarget.querySelector('[data-camera-settings]')) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      changeExpanded(false);
      return;
    }
    const shortcut = shortcutOf(event);
    if (shortcut === undefined) return;
    event.preventDefault();
    event.stopPropagation();
    if (shortcut === 'expand') changeExpanded(false);
    else togglePlayback(event.currentTarget);
  };
  // With one camera on the page the keys are its own. With more, they go to
  // the camera under the pointer or holding the focus, and to none otherwise.
  const holdsKeys = (): boolean => {
    if (!stage) return false;
    if (document.fullscreenElement !== null)
      return document.fullscreenElement === stage;
    // A tab that is not shown keeps its cameras in the page, hidden.
    const takers = [
      ...document.querySelectorAll('[data-camera-shortcuts]'),
    ].filter((taker) => taker.checkVisibility());
    if (takers.length === 1) return takers[0] === stage;
    return stage.matches(':hover, :focus-within');
  };
  const pageKeydown = (event: KeyboardEvent): void => {
    if (!shortcuts || (overview && expanded) || !holdsKeys() || !stage) return;
    const target = event.target instanceof Element ? event.target : null;
    // A dialog over the page, the camera's own settings among them, keeps its keys.
    if (target?.closest('[role="dialog"], [role="alertdialog"]')) return;
    const shortcut = shortcutOf(event);
    if (shortcut === undefined) return;
    event.preventDefault();
    if (shortcut === 'expand') void expand();
    else togglePlayback(stage);
  };
  const expand = async (): Promise<void> => {
    if (overview) {
      changeExpanded(!expanded);
      return;
    }
    if (!stage) return;
    try {
      if (document.fullscreenElement === stage) await document.exitFullscreen();
      else await stage.requestFullscreen();
    } catch {
      expanded = false;
    }
  };
</script>

{#snippet picture()}
  <CameraPicture
    {camera}
    {pictures}
    {alt}
    {watch}
    {view}
    bind:playing
    edgeControls
    actions={tools.overview ? undefined : tools.content}
    class="w-full rounded-sm"
  >
    {#if overview || fullscreenAvailable}<Button
        data-camera-fullscreen=""
        variant="secondary"
        size="icon-lg"
        class={[
          'camera-glass absolute end-3 top-3 z-20 min-h-touch-target min-w-touch-target',
          tools.overview && 'camera-overview-fullscreen',
        ]}
        label={expanded
          ? t('printerCameras.fullscreenExit')
          : t('printerCameras.fullscreen')}
        aria-keyshortcuts={shortcuts || expanded ? 'F' : undefined}
        onclick={() => void expand()}
      >
        {#if expanded}
          <XIcon class="size-6" aria-hidden="true" />
        {:else}
          <span
            class="slicer-icon inline-block size-6 shrink-0 bg-current"
            style:--icon={`url("${fullscreenIcon}")`}
            aria-hidden="true"
          ></span>
        {/if}
      </Button>{/if}
    {#if view === undefined && !tools.overview}
      <Button
        data-camera-generic-settings=""
        variant="secondary"
        size="icon-lg"
        class={[
          'camera-glass absolute end-3 bottom-3 z-20 min-h-touch-target min-w-touch-target',
          settingsOpen && 'opacity-0',
        ]}
        tabindex={settingsOpen ? -1 : undefined}
        aria-hidden={settingsOpen}
        label={t('printerCameras.settings')}
        onclick={async () => {
          if (document.fullscreenElement !== null)
            await document.exitFullscreen();
          settingsOpen = true;
        }}
      >
        <span
          class="slicer-icon inline-block size-6 shrink-0 bg-current"
          style:--icon={`url("${settingsIcon}")`}
          aria-hidden="true"
        ></span>
      </Button>
    {/if}
    {#if tools.overview && onOpenDetail}
      <Button
        data-camera-open-detail=""
        variant="secondary"
        size="icon-lg"
        class="camera-overview-detail camera-glass absolute end-3 z-20 min-h-touch-target min-w-touch-target"
        label={t('printerCameras.openDetail')}
        onclick={onOpenDetail}
      >
        <ExternalLinkIcon class="size-4" aria-hidden="true" />
      </Button>
    {/if}
    {#if overview && !expanded && problems.length > 0}
      <div
        data-part="camera-problems"
        class="pointer-events-auto absolute end-3 top-20 z-20"
      >
        <Popover>
          <PopoverTrigger>
            {#snippet child({ props })}
              <Button
                {...props}
                variant="secondary"
                size="icon-lg"
                class={[
                  'camera-glass min-h-touch-target min-w-touch-target',
                  hasError ? 'text-destructive' : 'text-state-attention-text',
                ]}
                label={t(
                  hasError
                    ? 'printerCameras.problemErrorSummary'
                    : 'printerCameras.problemWarningSummary',
                )}
              >
                <TriangleAlertIcon
                  class={[
                    'size-5',
                    hasError ? 'text-destructive' : 'text-state-attention-text',
                  ]}
                  aria-hidden="true"
                />
              </Button>
            {/snippet}
          </PopoverTrigger>
          <PopoverContent align="end" side="left" class="w-64 max-w-full">
            <p class="mb-1 text-xs text-muted-foreground">{camera.name}</p>
            <h3 class="mb-2 font-semibold">{t('printerCameras.problems')}</h3>
            <ul class="space-y-2 text-sm">
              {#each problems as problem (problem.id)}
                <li class="flex items-start gap-2">
                  <TriangleAlertIcon
                    class={[
                      'mt-0.5 size-4 shrink-0',
                      problem.severity === 'error'
                        ? 'text-destructive'
                        : 'text-state-attention-text',
                    ]}
                    aria-hidden="true"
                  />
                  <span
                    ><span class="sr-only"
                      >{t(
                        problem.severity === 'error'
                          ? 'printerCameras.problemError'
                          : 'printerCameras.problemWarning',
                      )}</span
                    >{problem.message}</span
                  >
                </li>
              {/each}
            </ul>
          </PopoverContent>
        </Popover>
      </div>
    {/if}
    <div
      class="pointer-events-none absolute inset-0 z-10"
      data-part="camera-overlay"
    >
      {@render overlay?.(camera)}
    </div>
    <CameraSettingsPanel
      bind:open={settingsOpen}
      title={t('printerCameras.settings')}
      description={camera.name}
    >
      <CameraDetails
        {camera}
        {declared}
        {deviceId}
        {pushUrl}
        {writable}
        {busy}
        {fault}
        {onSave}
      />
    </CameraSettingsPanel>
  </CameraPicture>
{/snippet}

<svelte:window onkeydown={pageKeydown} />

<div
  bind:this={stage}
  data-part="camera-stage"
  data-camera-overview={overview ? '' : undefined}
  data-camera-shortcuts={shortcuts ? '' : undefined}
  data-module-controls={tools.content === undefined ? undefined : ''}
  class={[
    '@container/camera relative',
    expanded && !overview && 'flex items-center justify-center bg-background',
  ]}
  onfullscreenchange={() => {
    if (!overview) expanded = document.fullscreenElement === stage;
  }}
>
  {#if overview && expanded}
    <AspectRatio ratio={16 / 9} class="bg-muted" />
    <Dialog open={expanded} onOpenChange={changeExpanded}>
      <DialogContent
        data-camera-workspace=""
        onkeydowncapture={workspaceKeydown}
        aria-describedby={undefined}
        showCloseButton={false}
        onCloseAutoFocus={restoreOverviewFocus}
      >
        <DialogTitle class="sr-only">{camera.name}</DialogTitle>
        <div
          data-part="camera-stage"
          data-module-controls={tools.content === undefined ? undefined : ''}
          class="workspace-camera @container/camera"
        >
          {@render picture()}
        </div>
      </DialogContent>
    </Dialog>
  {:else}
    {@render picture()}
  {/if}
</div>

<style>
  :global(
    body:has([data-camera-workspace])
      [data-slot='app-shell']
      > :has(> [data-slot='phone-bar'])
  ) {
    visibility: hidden;
    pointer-events: none;
  }

  :global([data-camera-workspace][data-slot='dialog-content']) {
    inset: 0;
    inline-size: 100%;
    max-inline-size: none;
    block-size: 100dvh;
    max-block-size: 100dvh;
    translate: none;
    padding: 0;
    border: 0;
    border-radius: 0;
    display: grid;
    align-items: safe center;
    justify-items: center;
    overflow-y: auto;
    overscroll-behavior: contain;
    gap: 0;
  }
  .workspace-camera {
    inline-size: min(100%, calc(100dvh * 16 / 9));
  }
  [data-camera-overview] :global([data-camera-dock]) {
    inset-block-end: calc(var(--spacing) * 3);
  }
  [data-camera-overview] :global([data-camera-open-detail]) {
    inset-block-end: calc(var(--spacing) * 3);
  }
  [data-camera-overview] :global([data-camera-fullscreen]) {
    inset-block-end: calc(var(--spacing) * 10);
    inset-inline-end: calc(var(--spacing-touch-target) + var(--spacing) * 5);
  }

  [data-part='camera-stage']:fullscreen :global([data-slot='aspect-ratio']) {
    max-inline-size: calc(100dvh * var(--aspect-ratio));
  }
  [data-part='camera-stage']:has(:global([data-camera-settings]))
    :global([data-part='camera-overlay']) {
    z-index: 30;
  }
  @container camera (width >= 48rem) {
    [data-part='camera-stage']:has(:global([data-camera-settings]))
      :global([data-camera-fullscreen]) {
      display: none;
    }
    [data-part='camera-stage']:has(:global([data-camera-settings]))
      :global([data-camera-dock]) {
      inset-inline-start: calc(
        (100% - min(var(--container-camera-settings), 100%)) / 2
      );
    }
  }
  @container camera (width < 48rem) {
    [data-part='camera-stage']
      :global([data-slot='aspect-ratio']:has([data-camera-settings])) {
      overflow: visible;
      margin-block-end: calc(
        min(var(--spacing-camera-settings-panel), 80dvh) + var(--spacing) * 3
      );
    }
  }
  @container camera (width < 32rem) {
    [data-part='camera-stage'] :global([data-slot='aspect-ratio']) {
      --camera-mobile-space: var(--spacing-camera-mobile-row);
    }
    [data-part='camera-stage'][data-module-controls]
      :global([data-slot='aspect-ratio']) {
      --camera-mobile-space: var(--spacing-camera-mobile-controls);
    }
    [data-part='camera-stage'] :global([data-slot='aspect-ratio']) {
      overflow: visible;
      margin-block-end: var(--camera-mobile-space);
    }
    [data-part='camera-stage'] :global([data-camera-dock]),
    [data-part='camera-stage'] :global([data-camera-generic-settings]) {
      inset-block-start: calc(
        100% + var(--camera-mobile-space) - var(--spacing-touch-target)
      );
      inset-block-end: auto;
    }
    [data-part='camera-stage'] :global([data-camera-fullscreen]) {
      inset-block-start: calc(var(--spacing) * 3);
      inset-block-end: auto;
      inset-inline-end: calc(var(--spacing) * 3);
    }
    [data-part='camera-stage'] :global([data-camera-generic-settings]) {
      inset-inline-start: auto;
      inset-inline-end: 0;
    }
    [data-part='camera-stage'] :global([data-camera-playback-label]) {
      display: none;
    }
    [data-part='camera-stage'][data-module-controls]
      :global([data-camera-dock]) {
      inset-block-start: calc(
        100% + var(--spacing-camera-mobile-row) + var(--spacing) * 2
      );
      inset-inline-start: calc(
        (var(--spacing-touch-target) + var(--spacing) * 2) * 2
      );
      translate: none;
    }
    [data-part='camera-stage'] :global([data-camera-settings]) {
      inset-block-start: calc(
        100% + var(--camera-mobile-space) + var(--spacing) * 3
      );
    }
    [data-part='camera-stage']
      :global([data-slot='aspect-ratio']:has([data-camera-settings])) {
      margin-block-end: calc(
        var(--camera-mobile-space) +
          min(var(--spacing-camera-settings-panel), 80dvh) + var(--spacing) * 3
      );
    }
  }
  @container camera (width >= 32rem) and (width < 56rem) {
    [data-part='camera-stage'][data-module-controls]
      :global([data-camera-dock]) {
      inset-block-end: calc(var(--spacing-touch-target) + var(--spacing) * 5);
    }
  }
  .slicer-icon {
    mask: var(--icon) center / contain no-repeat;
  }
  [data-camera-overview][data-part='camera-stage']
    :global([data-slot='aspect-ratio']) {
    margin-block-end: 0;
    overflow: hidden;
  }
  [data-camera-overview][data-part='camera-stage'] :global([data-camera-dock]) {
    inset-block-start: auto;
    inset-block-end: calc(var(--spacing) * 3);
    inset-inline-start: calc(var(--spacing) * 3);
    inset-inline-end: auto;
    translate: none;
  }
  [data-camera-overview][data-part='camera-stage']
    :global([data-camera-fullscreen]) {
    inset-block-start: calc(var(--spacing) * 3);
    inset-block-end: auto;
    inset-inline-end: calc(var(--spacing) * 3);
  }
  @container camera (width < 20rem) {
    [data-camera-overview][data-part='camera-stage']
      :global([data-camera-dock]) {
      inset-inline: 0;
      margin-inline: auto;
      inline-size: fit-content;
    }
  }
</style>
