<!-- The appearance room: how this app is drawn, and where it opens. -->
<script lang="ts">
  import type { Snippet } from 'svelte';

  import MonitorIcon from '@lucide/svelte/icons/monitor';
  import MoonIcon from '@lucide/svelte/icons/moon';
  import SunIcon from '@lucide/svelte/icons/sun';

  import { type HomePreference, homeOn, homesOffered } from '../../domain';
  import {
    type Clock,
    CLOCKS,
    formatNumber,
    formatting,
    localeName,
    LOCALES,
    localeOf,
    t,
    TEMPERATURE_UNITS,
    type TemperatureUnit,
  } from '../../i18n';
  import {
    DEFAULT_VIEW_FIELDS,
    type DefaultViewField,
    PAGE_SIZES,
    type PageSize,
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
    SettingsPane,
    ToggleGroup,
    ToggleGroupItem,
    viewModes,
    viewPreferences,
  } from '../../primitives';
  import { textSize, type TextSize } from '../../styles/text-size.svelte';
  import { theme, type ThemePreference } from '../../styles/theme.svelte';
  import HomeChoice from './home-choice.svelte';
  import type { SettingsAppearanceScreenProps } from './types';

  let {
    home,
    language,
    dashboards = true,
  }: SettingsAppearanceScreenProps = $props();

  // Automatic first, then every language named in itself.
  const AUTOMATIC = 'auto';
  const languages = $derived([
    { value: AUTOMATIC, label: t('settingsAppearance.language.auto') },
    ...LOCALES.map((tag) => ({ value: tag, label: localeName(tag) })),
  ]);

  const chooseLanguage = (next: string): void => {
    language?.choose(next === AUTOMATIC ? undefined : localeOf(next));
  };

  const THEME_ICON = {
    system: MonitorIcon,
    light: SunIcon,
    dark: MoonIcon,
  } as const;

  // The order the reference reads in.
  const THEMES: readonly ThemePreference[] = ['system', 'light', 'dark'];

  // Every key is written out rather than assembled from a value.
  const THEME_NAME = {
    system: 'settingsAppearance.theme.system',
    light: 'settingsAppearance.theme.light',
    dark: 'settingsAppearance.theme.dark',
  } as const;

  const CLOCK_NAME = {
    '24-hour': 'settingsAppearance.clock.24',
    '12-hour': 'settingsAppearance.clock.12',
  } as const;

  const TEMPERATURE_NAME = {
    celsius: 'settingsAppearance.temperature.celsius',
    fahrenheit: 'settingsAppearance.temperature.fahrenheit',
  } as const;

  /** The stored pick, or the shape the listing opens in until there is one. */
  const chosenView = (field: DefaultViewField): string =>
    viewPreferences.defaultView(field.id) ?? field.initial;

  // Both setters reject a word they do not know.
  const chooseTheme = (next: string): void => {
    theme.preference = next as ThemePreference;
  };

  const chooseTextSize = (next: string): void => {
    textSize.preference = next as TextSize;
  };

  const chooseClock = (next: string): void => {
    formatting.clock = next as Clock;
  };

  const chooseTemperature = (next: string): void => {
    formatting.temperature = next as TemperatureUnit;
  };

  // The store rejects a size no pager offers.
  const chooseRows = (next: string): void => {
    viewPreferences.rowsPerPage = Number(next) as PageSize;
  };

  // A server without dashboards does not offer them as the home page.
  const homes = $derived(homesOffered(dashboards));
  const homeShown = $derived(homeOn(home.home, dashboards));
</script>

{#snippet lookSection()}
  <div class="grid gap-section-block">
    <div class="flex flex-col gap-2">
      <h3 class="text-body font-medium">
        {t('settingsAppearance.theme.label')}
      </h3>
      <ToggleGroup
        type="single"
        variant="outline"
        value={theme.preference}
        onValueChange={chooseTheme}
        aria-label={t('settingsAppearance.theme.label')}
      >
        {#each THEMES as name (name)}
          {@const Icon = THEME_ICON[name]}
          <ToggleGroupItem value={name}>
            <Icon />
            {t(THEME_NAME[name])}
          </ToggleGroupItem>
        {/each}
      </ToggleGroup>
    </div>
    <div class="flex flex-col gap-2">
      <h3 class="text-body font-medium">
        {t('settingsAppearance.textSize.label')}
      </h3>
      <ToggleGroup
        type="single"
        variant="outline"
        value={textSize.preference}
        onValueChange={chooseTextSize}
        aria-label={t('settingsAppearance.textSize.label')}
      >
        <ToggleGroupItem value="small">
          {t('settingsAppearance.textSize.small')}
        </ToggleGroupItem>
        <ToggleGroupItem value="normal">
          {t('settingsAppearance.textSize.normal')}
        </ToggleGroupItem>
        <ToggleGroupItem value="large">
          {t('settingsAppearance.textSize.large')}
        </ToggleGroupItem>
      </ToggleGroup>
    </div>
  </div>
{/snippet}

{#snippet unitsSection()}
  <div class="grid gap-section-block">
    {#if language !== undefined}
      <div class="flex flex-col gap-2">
        <h3 class="text-body font-medium">
          {t('settingsAppearance.language.label')}
        </h3>
        <Select
          value={language.chosen ?? AUTOMATIC}
          items={languages}
          onValueChange={chooseLanguage}
        >
          <SelectTrigger
            class="w-full max-w-64"
            aria-label={t('settingsAppearance.language.label')}
          >
            <SelectValue placeholder={t('settingsAppearance.language.label')} />
          </SelectTrigger>
          <SelectContent>
            {#each languages as option (option.value)}
              <SelectItem value={option.value}>{option.label}</SelectItem>
            {/each}
          </SelectContent>
        </Select>
        <span class="text-sm text-muted-foreground">
          {t('settingsAppearance.language.note')}
        </span>
      </div>
    {/if}
    <div class="flex flex-col gap-2">
      <h3 class="text-body font-medium">
        {t('settingsAppearance.clock.label')}
      </h3>
      <ToggleGroup
        type="single"
        variant="outline"
        value={formatting.clock}
        onValueChange={chooseClock}
        aria-label={t('settingsAppearance.clock.label')}
      >
        {#each CLOCKS as name (name)}
          <ToggleGroupItem value={name}>
            {t(CLOCK_NAME[name])}
          </ToggleGroupItem>
        {/each}
      </ToggleGroup>
    </div>
    <div class="flex flex-col gap-2">
      <h3 class="text-body font-medium">
        {t('settingsAppearance.temperature.label')}
      </h3>
      <ToggleGroup
        type="single"
        variant="outline"
        value={formatting.temperature}
        onValueChange={chooseTemperature}
        aria-label={t('settingsAppearance.temperature.label')}
      >
        {#each TEMPERATURE_UNITS as name (name)}
          <ToggleGroupItem value={name}>
            {t(TEMPERATURE_NAME[name])}
          </ToggleGroupItem>
        {/each}
      </ToggleGroup>
    </div>
  </div>
{/snippet}

{#snippet openSection()}
  <HomeChoice
    value={homeShown}
    options={homes}
    onchange={(next: HomePreference) => {
      home.setHome(next);
    }}
  />
{/snippet}

<!-- Every row uses the same two columns, so the controls start at one edge. A
     narrow pane stacks each row. -->
{#snippet listRow(label: string, control: Snippet)}
  <div
    class="grid grid-cols-1 items-center gap-x-6 gap-y-2 px-panel-padding-mobile py-3 @md/pane:grid-cols-settings-form @lg/pane:px-panel-padding"
  >
    <h3 class="text-body font-medium">{label}</h3>
    {@render control()}
  </div>
{/snippet}

{#snippet rowsControl()}
  <!-- A toggle group and not the pager's own select. -->
  <ToggleGroup
    type="single"
    variant="outline"
    value={String(viewPreferences.rowsPerPage)}
    onValueChange={chooseRows}
    aria-label={t('settingsAppearance.rows.label')}
  >
    {#each PAGE_SIZES as size (size)}
      <ToggleGroupItem value={String(size)}>
        {formatNumber(size)}
      </ToggleGroupItem>
    {/each}
  </ToggleGroup>
{/snippet}

{#snippet listsSection()}
  <div
    class="mt-section-gap flex flex-col divide-y divide-border border-t border-border"
  >
    {@render listRow(t('settingsAppearance.rows.label'), rowsControl)}
    {#each DEFAULT_VIEW_FIELDS as field (field.id)}
      {#snippet viewControl()}
        <!-- `viewModes()` and not a list written here: the names, the words
             and the order are the listing's own. -->
        <ToggleGroup
          type="single"
          variant="outline"
          value={chosenView(field)}
          onValueChange={(next: string) => {
            viewPreferences.setDefaultView(field.id, next);
          }}
          aria-label={t(field.labelKey)}
        >
          {#each viewModes([...field.modes]) as option (option.value)}
            {@const Icon = option.icon}
            <ToggleGroupItem value={option.value}>
              <Icon />
              {option.label}
            </ToggleGroupItem>
          {/each}
        </ToggleGroup>
      {/snippet}
      {@render listRow(t(field.labelKey), viewControl)}
    {/each}
  </div>
{/snippet}

<div class="@container/appearance flex w-full min-w-0 flex-col gap-section-gap">
  <h2 data-slot="settings-section-title" class="text-lead font-semibold">
    {t('settingsAppearance.title')}
  </h2>
  <div
    data-slot="appearance-panels"
    class="grid min-w-0 grid-cols-settings-panels items-start gap-x-section-gap gap-y-form-gap @appearance-columns/appearance:gap-y-section-gap"
  >
    <div
      class="flex min-w-0 flex-col gap-form-gap @appearance-columns/appearance:gap-section-gap"
    >
      <SettingsPane title={t('settingsAppearance.look.title')} class="min-w-0">
        <div class="min-w-0 p-panel-padding-mobile @lg/pane:p-panel-padding">
          {@render lookSection()}
        </div>
      </SettingsPane>
      <SettingsPane title={t('settingsAppearance.units.title')} class="min-w-0">
        <div class="min-w-0 p-panel-padding-mobile @lg/pane:p-panel-padding">
          {@render unitsSection()}
        </div>
      </SettingsPane>
    </div>
    <div
      class="flex min-w-0 flex-col gap-form-gap @appearance-columns/appearance:gap-section-gap"
    >
      <SettingsPane
        title={t('settingsAppearance.startPage.title')}
        class="min-w-0"
      >
        <div class="p-panel-padding-mobile @lg/pane:p-panel-padding">
          {@render openSection()}
        </div>
      </SettingsPane>
      <SettingsPane
        title={t('settingsAppearance.lists.title')}
        description={t('settingsAppearance.lists.note')}
        class="min-w-0"
      >
        {@render listsSection()}
      </SettingsPane>
    </div>
  </div>
</div>
