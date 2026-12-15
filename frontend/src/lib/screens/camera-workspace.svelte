<!--
  One camera drawn small, on the Printers screen, a dashboard or a printer's
  Now tab, which opens into the camera workspace (ADR-20261126-hkw). The three
  places draw it alike, so it is built here once.
-->
<script lang="ts">
  import type {
    Camera,
    CameraDraft,
    CameraSettings,
    DataFault,
  } from '@prusa/connect-ui/data';
  import { describeFault } from '@prusa/connect-ui/i18n';
  import {
    CameraStage,
    printerHref,
    type CameraFeed,
  } from '@prusa/connect-ui/shell';
  import { getSlotContext, SlotOutlet } from '@prusa/connect-ui/slots';

  let {
    feed,
    settings,
    pushUrlOf,
    go,
    shortcuts = false,
  }: {
    feed: CameraFeed;
    /** The declared cameras, which the screen reads once it opens. */
    settings: CameraSettings;
    pushUrlOf: (camera: string) => string;
    go: (path: string) => void;
    /** Whether F and Space act on this camera, as they do on a printer's page. */
    shortcuts?: boolean;
  } = $props();

  const slots = getSlotContext();

  // The module that offers the camera's type, which alone draws over it.
  const owner = $derived(
    settings.types.find((row) => row.type === feed.camera.type)?.module,
  );
  const drawsView = $derived(
    owner !== undefined &&
      (slots?.registry.sections('camera-view') ?? []).some(
        (row) => row.namespace === owner,
      ),
  );
  const declared = $derived(
    settings.items.find((row) => row.name === feed.camera.name),
  );

  // The store is shared by every camera on the screen and keeps only the
  // last error, so each workspace keeps the fault of its own save.
  let refused = $state<DataFault | undefined>(undefined);
  const save = (draft: CameraDraft): void => {
    refused = undefined;
    void settings.save(draft).then((ok) => {
      if (!ok) refused = settings.error;
    });
  };
  const fault = $derived(
    refused === undefined ? undefined : describeFault(refused),
  );

  const { device_id: deviceId, name } = $derived(feed.camera);
</script>

{#snippet view(camera: Camera)}
  <SlotOutlet
    screen="printer-detail"
    name="camera-view"
    camera={camera.name}
    namespace={owner}
    class="size-full"
  />
{/snippet}
{#snippet overlay(camera: Camera)}
  {#if owner !== undefined}
    <SlotOutlet
      screen="printer-detail"
      name="camera-overlay"
      camera={camera.name}
      namespace={owner}
    />
  {/if}
{/snippet}

<CameraStage
  {...feed}
  overview
  {shortcuts}
  view={drawsView ? view : undefined}
  {overlay}
  alt={name}
  {declared}
  {deviceId}
  pushUrl={pushUrlOf(name)}
  writable={settings.allowed === true && declared !== undefined}
  busy={settings.pending !== undefined}
  {fault}
  onSave={save}
  onOpenDetail={deviceId === ''
    ? undefined
    : () => {
        go(`${printerHref(deviceId, 'cameras')}#camera-${name}`);
      }}
/>
