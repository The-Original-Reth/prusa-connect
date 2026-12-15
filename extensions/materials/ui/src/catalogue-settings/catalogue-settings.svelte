<!--
  The catalogue the module holds, and the buttons that load a newer one: a
  download from GitHub, or a ZIP the person uploads. While the server's config
  names the catalogue file, both are off and the pane says why.

  A settings pane takes no props. The host draws it on the Extensions screen
  with no heading, so the pane names itself, and that screen's ground is the
  pane's own colour, so the pane is edged. Whoever opens the pane while an
  import runs (somebody else may have started it) sees it finish: the poll
  starts on mount and ends with the host's signal or when the pane goes.
-->
<script lang="ts">
  import { formatBytes, formatDateTime } from '@prusa/connect-ui/i18n';
  import {
    Button,
    FaultAlert,
    ListingSkeleton,
    Progress,
    SettingsPane,
    SettingsRow,
  } from '@prusa/connect-ui/primitives';
  import { onMount, untrack } from 'svelte';

  import { heldCatalogue } from '../catalogue.svelte';
  import FaultNote from '../materials-page/fault-note.svelte';
  import { heldHost } from '../host';
  import { heldList } from '../list.svelte';

  const catalogue = heldCatalogue();
  const list = heldList();
  const host = heldHost();
  const t = host.t;

  const status = $derived(catalogue.status);
  const meta = $derived(status?.meta);
  const running = $derived(status?.import.phase === 'running');
  const managed = $derived(status?.managed === true);
  // Without the upload route in the grant, no ZIP arrives as a file.
  const uploads = $derived(status?.uploads !== false);

  // Where the archive is, for a person whose server cannot reach it.
  const ARCHIVE =
    'https://github.com/OpenPrintTag/openprinttag-database/archive/refs/heads/main.zip';

  // The line under the meta rows while a ZIP goes up or an import runs: the
  // step's text, and the share done, or null for a bar that only moves.
  const progress = $derived.by(
    (): { text: string; value: number | null } | undefined => {
      if (catalogue.sent !== undefined) {
        return {
          text: t('materials.settings.stepUpload'),
          value: catalogue.sent * 100,
        };
      }
      const run = status?.import;
      if (run?.phase !== 'running') return undefined;
      const done = run.done ?? 0;
      const total = run.total ?? 0;
      const value = total > 0 ? (done / total) * 100 : null;
      switch (run.step) {
        case 'download':
          return {
            text: t('materials.settings.stepDownload', {
              size: formatBytes(done),
            }),
            value,
          };
        case 'read':
          return { text: t('materials.settings.stepRead'), value: null };
        case 'store':
          return {
            text: t(
              total > 0 && done === total
                ? 'materials.settings.stepFinish'
                : 'materials.settings.stepStore',
            ),
            value,
          };
        default:
          return { text: t('materials.settings.running'), value: null };
      }
    },
  );
  const counts = $derived(
    meta
      ? ([
          ['brands', meta.brands],
          ['materials', meta.materials],
          ['packages', meta.packages],
          ['containers', meta.containers],
        ] as const)
      : [],
  );

  // The step a failed import stopped at; the error itself is in the module's log.
  const failedText = {
    download: 'materials.settings.failedDownload',
    catalogue: 'materials.settings.failedCatalogue',
    store: 'materials.settings.failedStore',
  } as const;

  // The server keeps the last import's outcome until it restarts, so it is
  // announced only to a pane that saw the import run. While the config sets
  // the file, every start imports it, so that outcome is always the news.
  let seen = $state(false);
  $effect(() => {
    if (running) seen = true;
  });

  // Ends with the host's signal or when this pane is destroyed.
  const ended = new AbortController();
  const signal = AbortSignal.any([ended.signal, host.signal]);

  onMount(() => {
    void catalogue.read();

    return () => ended.abort();
  });

  // Whatever started the import (this pane, another one, a start of the
  // module), the pane follows it to the end. One loop runs at a time.
  $effect(() => {
    if (running) untrack(() => catalogue.poll(signal));
  });

  const download = async (): Promise<void> => {
    if (await catalogue.download()) seen = true;
  };

  let picker: HTMLInputElement | undefined = $state();

  const upload = async (): Promise<void> => {
    const file = picker?.files?.[0];
    // The same file picked twice is a change again.
    if (picker) picker.value = '';
    if (file && (await catalogue.upload(file))) seen = true;
  };
</script>

{#snippet actions()}
  <Button
    variant="secondary"
    disabled={running || catalogue.busy || managed || !uploads}
    onclick={() => picker?.click()}
  >
    {t('materials.settings.upload')}
  </Button>
  <!-- eslint-disable-next-line svelte/no-restricted-html-elements -- FileDropzone draws a drop zone; this picker opens from the Upload ZIP button -->
  <input
    bind:this={picker}
    type="file"
    accept=".zip,application/zip"
    aria-hidden="true"
    tabindex="-1"
    class="sr-only"
    onchange={upload}
  />
  <Button disabled={running || catalogue.busy || managed} onclick={download}>
    {t('materials.settings.download')}
  </Button>
{/snippet}

<SettingsPane
  title={t('materials.settings.title')}
  edged
  actions={list.mayWrite ? actions : undefined}
>
  <div
    class="flex max-w-3xl flex-col gap-section-gap p-panel-padding-mobile @lg/pane:p-panel-padding"
  >
    {#if !catalogue.loaded}
      <ListingSkeleton label={t('materials.settings.reading')} rows={3} />
    {:else if meta}
      <div class="flex flex-col gap-form-note">
        <SettingsRow label={t('materials.settings.version')}>
          {#snippet control()}{meta.last_modified}{/snippet}
        </SettingsRow>
        <SettingsRow label={t('materials.settings.hash')}>
          {#snippet control()}<code>{meta.data_hash.slice(0, 12)}</code
            >{/snippet}
        </SettingsRow>
        {#each counts as [name, value] (name)}
          <SettingsRow label={t(`materials.settings.${name}`)}>
            {#snippet control()}<span data-part={name}>{value}</span>{/snippet}
          </SettingsRow>
        {/each}
        {#if meta.skipped > 0}
          <SettingsRow label={t('materials.settings.skipped')}>
            {#snippet control()}<span data-part="skipped">{meta.skipped}</span
              >{/snippet}
          </SettingsRow>
        {/if}
        <SettingsRow label={t('materials.settings.imported')}>
          {#snippet control()}{formatDateTime(meta.imported_at)}{/snippet}
        </SettingsRow>
      </div>
    {:else}
      <p class="text-body">{t('materials.settings.none')}</p>
    {/if}
    {#if managed}
      <p data-part="managed" class="text-body text-muted-foreground">
        {t('materials.settings.managed')}
      </p>
    {:else if list.mayWrite && !uploads}
      <p data-part="uploads-off" class="text-body text-muted-foreground">
        {t('materials.settings.uploadsOff')}
      </p>
    {:else if list.mayWrite && catalogue.loaded}
      <p data-part="guide" class="text-body text-muted-foreground">
        {t('materials.settings.guide')}
        <a href={ARCHIVE} class="underline underline-offset-4">
          {t('materials.settings.guideLink')}
        </a>
      </p>
    {/if}
    {#if status?.import.phase === 'failed'}
      <FaultAlert
        fault={{
          code: undefined,
          detail: undefined,
          title: t(failedText[status.import.reason ?? 'download']),
        }}
      />
    {:else if (seen || managed) && status?.import.phase === 'idle' && status.import.finished}
      <p data-part="result" class="text-body text-muted-foreground">
        {status.import.unchanged
          ? t('materials.settings.unchanged')
          : t('materials.settings.updated')}
      </p>
    {/if}
    {#if progress}
      <div data-part="running" class="flex flex-col gap-form-note">
        <p class="text-body text-muted-foreground">{progress.text}</p>
        <Progress value={progress.value} aria-label={progress.text} />
      </div>
    {/if}
    <FaultNote fault={catalogue.fault} />
  </div>
</SettingsPane>
