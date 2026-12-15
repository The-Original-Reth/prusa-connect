<!--
  The Cameras tab of a printer's page: one card per camera that watches the
  printer, with its picture and, beside it on a wide card, what the camera is
  and the sections modules draw for it. A person the server lets declare
  cameras also gets the controls: add and remove, the camera's settings beside
  its picture, and the address a push camera sends its pictures to.

  A camera written in the configuration file offers no control, because the
  server refuses a write to it.
-->
<script lang="ts">
  import { SvelteSet } from 'svelte/reactivity';
  import { tick } from 'svelte';
  import PlusIcon from '@lucide/svelte/icons/plus';
  import Trash2Icon from '@lucide/svelte/icons/trash-2';

  import {
    type Camera,
    cameraTypeOf,
    type CameraDeclaration,
    type CameraDraft,
  } from '../../data';
  import { describeFault, t } from '../../i18n';
  import {
    AspectRatio,
    Badge,
    Button,
    Card,
    CardAction,
    CardContent,
    CardHeader,
    CardTitle,
    ConfirmDialog,
    EmptyState,
    FaultAlert,
    Skeleton,
  } from '../../primitives';
  import CameraStage from './camera-stage.svelte';
  import CameraDialog from './camera-dialog.svelte';
  import { CAMERA_TYPE_KEYS, type PrinterCamerasPanelProps } from './types';

  let {
    deviceId,
    selectedCamera,
    printerName,
    cameras,
    loaded,
    error,
    picturesOf,
    settings,
    pushUrlOf,
    watch,
    viewOf,
    foot,
    overlay,
  }: PrinterCamerasPanelProps = $props();

  let adding = $state(false);
  // The camera whose settings were last saved in place, which shows why a
  // save was refused.
  let saved = $state<string>();

  const manage = $derived(settings.allowed === true);
  const busy = $derived(settings.pending !== undefined);
  const fault = $derived(
    settings.error === undefined ? undefined : describeFault(settings.error),
  );
  const taken = $derived(settings.items.map((camera) => camera.name));

  const declarationOf = (name: string): CameraDeclaration | undefined =>
    settings.items.find((camera) => camera.name === name);

  // The listed cameras, and a card for each declared one the server does not
  // run yet, or could not start, so it can still be changed or removed.
  const rows = $derived<readonly Camera[]>([
    ...cameras,
    ...settings
      .of(deviceId)
      .filter((declared) => !cameras.some((row) => row.name === declared.name))
      .map((declared) => ({
        name: declared.name,
        type: declared.type,
        device_id: deviceId,
        formats: [],
        serving: false,
        snapshot: false,
        stream: false,
        watch: false,
      })),
  ]);

  let focusedCamera: string | undefined;
  $effect(() => {
    if (selectedCamera === undefined) {
      focusedCamera = undefined;
      return;
    }
    const selected = rows.find((row) => row.name === selectedCamera);
    if (!selected || focusedCamera === selected.name) return;
    focusedCamera = selected.name;
    void tick().then(() => {
      const card = document.getElementById(`camera-${selected.name}`);
      card?.scrollIntoView({ block: 'start' });
      card?.focus({ preventScroll: true });
    });
  });

  const typeLabel = (camera: CameraDeclaration): string => {
    const type = cameraTypeOf(camera);
    const key = CAMERA_TYPE_KEYS[type];
    if (key !== undefined) return t(key);

    // A module's type is named by the title its module gave it.
    return (
      settings.types.find((row) => row.type === camera.type)?.title ?? type
    );
  };

  const altOf = (camera: string): string =>
    t('printerDetailCameras.alt', { camera, printer: printerName });

  // The cameras whose live view a person started. A stream costs the
  // camera, the network and this server while it runs, so it runs only
  // while somebody asked for it.
  const playing = new SvelteSet<string>();
  const play =
    (name: string) =>
    (on: boolean): void => {
      if (on) playing.add(name);
      else playing.delete(name);
    };

  // A camera that goes is forgotten, so one added again under its name
  // starts on its still frame rather than playing.
  $effect(() => {
    for (const name of playing) {
      if (!cameras.some((camera) => camera.name === name)) playing.delete(name);
    }
  });

  // A camera that takes the pictures it is sent: one of push's type, or a
  // generic one with no address of its own to fetch them from.
  const takesPushes = (camera: CameraDeclaration): boolean => {
    const type = cameraTypeOf(camera);

    return (
      type === 'push' ||
      (type === 'generic' && typeof camera.config.snapshot_url !== 'string')
    );
  };

  const add = async (draft: CameraDraft): Promise<void> => {
    saved = undefined;
    if (await settings.save(draft)) adding = false;
  };

  const change = (draft: CameraDraft): void => {
    saved = draft.name;
    void settings.save(draft);
  };

  // A refused save shows where it was made: in the dialog, beside the
  // camera, or above the cameras for a removal.
  const saveFault = $derived(settings.failed === 'save' ? fault : undefined);
</script>

<div class="@container/cameras flex flex-col gap-6" data-part="camera-list">
  {#if manage && (!loaded || rows.length > 0 || error !== undefined)}
    <div class="flex items-center justify-end gap-4">
      <Button
        size="sm"
        disabled={busy}
        onclick={() => {
          adding = true;
        }}
      >
        <PlusIcon aria-hidden="true" />
        {t('printerCameras.add')}
      </Button>
    </div>
  {/if}
  {#if manage && fault && settings.failed !== 'save'}
    <FaultAlert {fault} />
  {/if}

  {#if error !== undefined}
    <FaultAlert fault={describeFault(error)} />
  {:else if !loaded}
    <Card>
      <CardContent>
        <div aria-busy="true" aria-label={t('printerDetailCameras.loading')}>
          <AspectRatio ratio={16 / 9}>
            <Skeleton class="size-full" />
          </AspectRatio>
        </div>
      </CardContent>
    </Card>
  {:else if rows.length === 0}
    <EmptyState
      size="sm"
      heading={t('printerDetailCameras.empty.heading')}
      description={t('printerDetailCameras.empty.note')}
    >
      {#snippet action()}
        {#if manage}
          <Button
            size="sm"
            class="mt-3"
            disabled={busy}
            onclick={() => {
              adding = true;
            }}
          >
            <PlusIcon aria-hidden="true" />
            {t('printerCameras.add')}
          </Button>
        {/if}
      {/snippet}
    </EmptyState>
  {/if}

  {#each rows as camera (camera.name)}
    {@const declared = declarationOf(camera.name)}
    {@const moduleView = viewOf?.(camera)}
    {@const writable = manage && declared !== undefined}
    {#snippet removeTrigger({ props }: { props: Record<string, unknown> })}
      <Button {...props} variant="destructive" size="md" disabled={busy}>
        <Trash2Icon class="size-5" aria-hidden="true" />
        {t('printerCameras.removeCamera')}
      </Button>
    {/snippet}
    <Card
      id={`camera-${camera.name}`}
      tabindex={-1}
      data-part="camera"
      class="scroll-mt-(--app-header-height) @max-lg/cameras:gap-2"
    >
      <CardHeader data-part="camera-header">
        <CardTitle class="flex flex-wrap items-center gap-2">
          <h2 class="contents">{camera.name}</h2>
          {#if declared !== undefined}
            <Badge variant="secondary" data-part="type">
              {typeLabel(declared)}
            </Badge>
          {/if}
          {#if !camera.serving}
            <Badge variant="secondary">
              {t('printerDetailCameras.notServing')}
            </Badge>
          {/if}
        </CardTitle>
        {#if manage && declared !== undefined}
          <CardAction>
            <ConfirmDialog
              trigger={removeTrigger}
              title={t('printerCameras.removeTitle', { name: camera.name })}
              description={t('printerCameras.removeDetail')}
              confirmLabel={t('printerCameras.remove')}
              onConfirm={() => {
                void settings.remove(declared);
              }}
            />
          </CardAction>
        {/if}
      </CardHeader>
      <CardContent data-part="camera-body" class="flex flex-col gap-4">
        <CameraStage
          {camera}
          {declared}
          {deviceId}
          {watch}
          {overlay}
          pictures={picturesOf(camera)}
          alt={altOf(camera.name)}
          view={moduleView}
          {writable}
          {busy}
          pushUrl={manage && declared !== undefined && takesPushes(declared)
            ? pushUrlOf(camera.name)
            : undefined}
          fault={saved === camera.name ? saveFault : undefined}
          onSave={change}
          bind:playing={() => playing.has(camera.name), play(camera.name)}
          shortcuts
        />
        {@render foot?.(camera.name)}
      </CardContent>
    </Card>
  {/each}
</div>

<CameraDialog
  open={adding}
  {deviceId}
  {printerName}
  types={settings.types}
  {taken}
  {busy}
  fault={adding && saved === undefined ? saveFault : undefined}
  onOpenChange={(next: boolean) => {
    if (!next && !busy) adding = false;
  }}
  onSave={(draft: CameraDraft) => {
    void add(draft);
  }}
/>

<style>
  @container card (width < 32rem) {
    [data-part='camera-list'] :global([data-part='camera-header']) {
      display: flex;
      align-items: center;
      gap: calc(var(--spacing) * 2);
    }
    [data-part='camera-list']
      :global([data-part='camera-header'] [data-slot='card-title']) {
      flex: 1;
      min-inline-size: 0;
    }
    [data-part='camera-list']
      :global([data-part='camera-header'] [data-slot='card-action']) {
      flex-shrink: 0;
    }
  }
</style>
