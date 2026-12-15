<!--
  The places the app can open on, as a group of radio cards: each with a
  small drawing, its name and one line on what it does. The name stretches
  over its card, so a press anywhere on the card picks it.
-->
<script lang="ts">
  import type { HomePreference } from '../../domain';
  import { t } from '../../i18n';
  import { Label, RadioGroup, RadioGroupItem } from '../../primitives';

  let {
    value,
    options,
    onchange,
  }: {
    value: HomePreference;
    options: readonly HomePreference[];
    onchange: (next: HomePreference) => void;
  } = $props();
  const uid = $props.id();

  // Every key is written out rather than assembled from a value.
  const NAME_KEY = {
    dashboard: 'settingsAppearance.home.dashboard',
    auto: 'settingsAppearance.home.auto',
    'all-printers': 'settingsAppearance.home.allPrinters',
  } as const;

  const NOTE_KEY = {
    dashboard: 'settingsAppearance.home.dashboardNote',
    auto: 'settingsAppearance.home.autoNote',
    'all-printers': 'settingsAppearance.home.allPrintersNote',
  } as const;

  const picked = (next: string): void => {
    const choice = options.find((known) => known === next);
    if (choice !== undefined) onchange(choice);
  };
</script>

<!-- The drawing is decoration. -->
{#snippet drawing(choice: HomePreference)}
  <span
    aria-hidden="true"
    class="rounded-input grid h-12 w-20 shrink-0 gap-1 border border-border bg-muted p-1.5 {choice ===
    'auto'
      ? 'grid-cols-5 grid-rows-2'
      : 'grid-cols-3 grid-rows-2'}"
  >
    {#if choice === 'dashboard'}
      <span class="rounded-badge col-span-2 bg-control-on"></span>
      <span class="rounded-badge border border-border bg-card"></span>
      <span class="rounded-badge border border-border bg-card"></span>
      <span class="rounded-badge col-span-2 border border-border bg-card"
      ></span>
    {:else if choice === 'auto'}
      <span class="rounded-badge col-span-3 row-span-2 bg-control-on"></span>
      <span class="rounded-badge border border-border bg-card"></span>
      <span class="rounded-badge border border-border bg-card"></span>
      <span class="rounded-badge border border-border bg-card"></span>
      <span class="rounded-badge border border-border bg-card"></span>
    {:else}
      {#each [0, 1, 2, 3, 4, 5] as tile (tile)}
        <span class="rounded-badge border border-control-on bg-card"></span>
      {/each}
    {/if}
  </span>
{/snippet}

<RadioGroup
  {value}
  onValueChange={picked}
  aria-label={t('settingsAppearance.startPage.title')}
>
  {#each options as choice (choice)}
    <div
      data-part="home"
      class="rounded-card relative flex items-center gap-3 border border-border p-2 hover:bg-accent has-aria-checked:border-control-on has-aria-checked:bg-selected/10 has-aria-checked:ring-1 has-aria-checked:ring-control-on"
    >
      <RadioGroupItem
        id="{uid}-{choice}"
        value={choice}
        aria-describedby="{uid}-{choice}-note"
      />
      {@render drawing(choice)}
      <div class="flex min-w-0 flex-col gap-0.5">
        <Label
          variant="option"
          for="{uid}-{choice}"
          class="cursor-pointer after:absolute after:inset-0"
        >
          {t(NAME_KEY[choice])}
        </Label>
        <span id="{uid}-{choice}-note" class="text-sm text-muted-foreground">
          {t(NOTE_KEY[choice])}
        </span>
      </div>
    </div>
  {/each}
</RadioGroup>
