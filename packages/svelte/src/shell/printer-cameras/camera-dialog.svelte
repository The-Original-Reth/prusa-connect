<!--
  The dialog that adds a camera: its name, its type, the printer it watches
  and, for a generic or MJPEG camera, the two addresses it is read from. A
  camera that exists is changed beside its picture in the Cameras tab.

  The fields start empty each time it opens.
-->
<script lang="ts">
  import { type CameraDraft, type CameraTypeChoice } from '../../data';
  import { t, type FaultText } from '../../i18n';
  import {
    Button,
    Collapsible,
    CollapsibleContent,
    CollapsibleTrigger,
    Dialog,
    DialogClose,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
    FaultAlert,
    Field,
    Input,
    Label,
    RadioGroup,
    RadioGroupItem,
  } from '../../primitives';
  import { CAMERA_TYPE_KEYS } from './types';

  // A new camera is generic unless the server offers more: it takes the
  // pictures a camera sends, or fetches them, and may also stream. A camera of
  // another type, such as push or mjpeg, is listed and changed as it is.
  const GENERIC = 'generic';

  let {
    open,
    deviceId,
    printerName,
    types,
    taken,
    busy,
    fault,
    onOpenChange,
    onSave,
  }: {
    open: boolean;
    /** The printer a new camera watches. */
    deviceId: string;
    printerName: string;
    /**
     * The types a new camera may be declared as, as the server listed them.
     * Empty offers the core's generic camera alone.
     */
    types: readonly CameraTypeChoice[];
    /** The camera names already declared, which a new camera may not take. */
    taken: readonly string[];
    busy: boolean;
    /** Why the last save was refused. */
    fault: FaultText | undefined;
    onOpenChange: (open: boolean) => void;
    onSave: (draft: CameraDraft) => void;
  } = $props();

  // The server's rule for an instance name, a DNS label of at most 63
  // characters, so a name it would refuse is refused here first.
  const NAME_PATTERN = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

  const uid = $props.id();
  const typeId = `${uid}-type`;
  const sourceId = `${uid}-source`;

  let name = $state('');
  // The type a new camera is declared as, which the person picks when the app
  // offers more than one.
  let chosen = $state(GENERIC);
  let source = $state('send');
  let snapshotUrl = $state('');
  let streamUrl = $state('');
  let attempted = $state(false);
  // True from a send until the name is typed again.
  let sent = $state(false);

  // Emptied each time the dialog opens.
  $effect.pre(() => {
    if (!open) return;
    name = '';
    chosen = GENERIC;
    source = 'send';
    snapshotUrl = '';
    streamUrl = '';
    attempted = false;
    sent = false;
  });

  // A generic camera needs no address: with none it takes the images the
  // camera sends. An MJPEG camera reads at least one.
  const needsUrl = $derived(chosen === 'mjpeg');
  const takesUrls = $derived(chosen === 'generic' || chosen === 'mjpeg');

  // A core type is named in the reader's language and a module's type by the
  // title its module gave it.
  const typeOptions = $derived(
    (types.length > 0 ? types : [{ type: GENERIC }]).map(
      (row: CameraTypeChoice | { type: string; title?: undefined }) => ({
        value: row.type,
        label:
          row.type === GENERIC
            ? t('printerCameras.form.otherCamera')
            : (row.title ?? t(CAMERA_TYPE_KEYS[row.type] ?? row.type)),
      }),
    ),
  );

  const fetchesSnapshot = $derived(chosen === 'generic' && source === 'fetch');
  const savedSnapshot = $derived(
    takesUrls && (chosen !== 'generic' || fetchesSnapshot)
      ? snapshotUrl.trim()
      : '',
  );
  const savedStream = $derived(takesUrls ? streamUrl.trim() : '');

  const nameError = $derived.by(() => {
    const typed = name.trim();
    if (typed === '')
      return attempted ? t('printerCameras.form.missingName') : '';
    if (!NAME_PATTERN.test(typed)) return t('printerCameras.form.badName');
    // Once sent, the list may already hold the new name while the dialog
    // closes. A name somebody else took first comes back as the server's fault.
    if (!sent && taken.includes(typed)) {
      return t('printerCameras.form.takenName');
    }

    return '';
  });

  // An MJPEG camera with neither address declares nothing to show.
  const urlError = $derived(
    attempted &&
      needsUrl &&
      snapshotUrl.trim() === '' &&
      streamUrl.trim() === ''
      ? t('printerCameras.form.missingUrl')
      : '',
  );

  const blocked = $derived(
    busy ||
      nameError !== '' ||
      name.trim() === '' ||
      (needsUrl && savedSnapshot === '' && savedStream === '') ||
      (fetchesSnapshot && savedSnapshot === ''),
  );

  const submit = (event: SubmitEvent): void => {
    event.preventDefault();
    attempted = true;
    if (blocked) return;

    sent = true;
    onSave({
      name: name.trim(),
      type: chosen,
      printer: deviceId,
      snapshotUrl: savedSnapshot,
      streamUrl: savedStream,
    });
  };

  const urlProps = (
    value: string,
    set: (next: string) => void,
  ): Record<string, unknown> => ({
    value,
    type: 'url',
    autocomplete: 'off',
    oninput: (event: Event & { currentTarget: HTMLInputElement }) => {
      set(event.currentTarget.value);
    },
  });
</script>

<Dialog {open} {onOpenChange}>
  <DialogContent class="h-208 max-h-dialog-height overflow-y-auto">
    <form class="flex min-h-full flex-col gap-4" onsubmit={submit}>
      <DialogHeader>
        <DialogTitle>{t('printerCameras.form.addTitle')}</DialogTitle>
        <DialogDescription
          >{t('printerCameras.form.printerContext', {
            printer: printerName,
          })}</DialogDescription
        >
      </DialogHeader>
      {#if fault}
        <FaultAlert {fault} />
      {/if}
      {#if typeOptions.length > 1}
        <div class="flex flex-col gap-2">
          <Label id={typeId}>{t('printerCameras.form.type')}</Label>
          <RadioGroup
            value={chosen}
            onValueChange={(next: string) => {
              chosen = next;
            }}
            aria-labelledby={typeId}
            disabled={busy}
            class="grid-cols-1 sm:grid-cols-2"
          >
            {#each typeOptions as option (option.value)}
              <div
                class={[
                  'flex items-center gap-3 rounded-sm border p-3',
                  chosen === option.value ? 'border-primary' : 'border-border',
                ]}
              >
                <RadioGroupItem
                  value={option.value}
                  id={`${typeId}-${option.value}`}
                />
                <Label
                  variant="option"
                  for={`${typeId}-${option.value}`}
                  class="flex-1">{option.label}</Label
                >
              </div>
            {/each}
          </RadioGroup>
        </div>
      {/if}
      <Field
        label={t('printerCameras.form.name')}
        description={t('printerCameras.form.idNote')}
        error={nameError}
        control={Input}
        controlProps={{
          value: name,
          type: 'text',
          placeholder: 'coreone-front',
          autocomplete: 'off',
          disabled: busy,
          oninput: (event: Event & { currentTarget: HTMLInputElement }) => {
            name = event.currentTarget.value;
            sent = false;
          },
        }}
      />
      {#if chosen === 'generic'}
        <div class="flex flex-col gap-2">
          <Label id={sourceId}>{t('printerCameras.form.pictureSource')}</Label>
          <RadioGroup
            value={source}
            onValueChange={(next: string) => {
              source = next;
            }}
            aria-labelledby={sourceId}
            disabled={busy}
          >
            {#each ['send', 'fetch'] as mode (mode)}
              <div class="flex items-center gap-3">
                <RadioGroupItem value={mode} id={`${sourceId}-${mode}`} />
                <Label variant="option" for={`${sourceId}-${mode}`}
                  >{t(
                    mode === 'send'
                      ? 'printerCameras.form.sourceSend'
                      : 'printerCameras.form.sourceFetch',
                  )}</Label
                >
              </div>
            {/each}
          </RadioGroup>
          {#if source === 'send'}
            <p class="text-sm text-muted-foreground">
              {t('printerCameras.form.sendNext')}
            </p>
          {/if}
        </div>
      {/if}
      {#if takesUrls}
        {#if chosen !== 'generic' || fetchesSnapshot}
          <Field
            label={t('printerCameras.form.snapshotUrl')}
            error={urlError}
            control={Input}
            controlProps={{
              ...urlProps(snapshotUrl, (next) => {
                snapshotUrl = next;
              }),
              disabled: busy,
              required: fetchesSnapshot,
              placeholder: 'http://192.168.1.42/snapshot.jpg',
            }}
          />
        {/if}
        <Field
          label={t('printerCameras.form.optionalStream')}
          description={t('printerCameras.form.streamShortNote')}
          control={Input}
          controlProps={{
            ...urlProps(streamUrl, (next) => {
              streamUrl = next;
            }),
            disabled: busy,
            placeholder: 'rtsp://192.168.1.42/live',
          }}
        />
        <Collapsible>
          <CollapsibleTrigger variant="inline"
            >{t('printerCameras.form.streamFormats')}</CollapsibleTrigger
          >
          <CollapsibleContent class="text-sm text-muted-foreground"
            ><p>{t('printerCameras.form.streamUrlNote')}</p></CollapsibleContent
          >
        </Collapsible>
      {:else if chosen.includes('/')}
        <!-- A module's camera is set up on the camera itself, by the module
             that offers its type (ADR-20261126-hkw). -->
        <p class="text-sm text-muted-foreground">
          {t('printerCameras.form.moduleNext')}
        </p>
      {/if}
      <DialogFooter class="mt-auto">
        <DialogClose>
          {#snippet child({ props })}
            <Button {...props} variant="secondary" disabled={busy}>
              {t('primitives.cancel')}
            </Button>
          {/snippet}
        </DialogClose>
        <Button type="submit" disabled={blocked} aria-busy={busy}>
          {t('printerCameras.form.add')}
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
