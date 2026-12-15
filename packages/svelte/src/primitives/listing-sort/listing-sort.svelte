<!--
  The sort of a listing that draws no column header to sort from: a field
  menu, then a button for each direction.
-->
<script lang="ts">
  import ArrowDownIcon from '@lucide/svelte/icons/arrow-down';
  import ArrowUpIcon from '@lucide/svelte/icons/arrow-up';

  import { t } from '../../i18n';
  import Select from '../select/select.svelte';
  import SelectContent from '../select/select-content.svelte';
  import SelectItem from '../select/select-item.svelte';
  import SelectTrigger from '../select/select-trigger.svelte';
  import SelectValue from '../select/select-value.svelte';
  import type { ListingSortProps } from './types';

  let { choices, field, order, onSort }: ListingSortProps = $props();

  const items = $derived(
    choices.map((choice) => ({ value: choice.field, label: choice.label })),
  );
  const selected = $derived(choices.find((choice) => choice.field === field));
</script>

<div class="flex items-center gap-1">
  <Select
    value={selected?.field ?? ''}
    onValueChange={(value: string) => {
      const choice = choices.find((one) => one.field === value);
      if (choice !== undefined) onSort(choice.field, choice.order);
    }}
    {items}
  >
    <SelectTrigger
      size="sm"
      aria-label={t('primitives.listing.sortBy')}
      class="w-fit"
    >
      <SelectValue placeholder={t('primitives.listing.sortBy')} />
    </SelectTrigger>
    <SelectContent aria-label={t('primitives.listing.sortBy')}>
      {#each choices as choice (choice.field)}
        <SelectItem value={choice.field}>
          {choice.label}
        </SelectItem>
      {/each}
    </SelectContent>
  </Select>

  {#if selected}
    {@const choice = selected}
    <span data-slot="table-sort-directions" class="inline-flex items-stretch">
      <button
        type="button"
        aria-label={choice.directionLabels?.asc ??
          `${choice.label}: ${t('primitives.listing.ascending')}`}
        aria-pressed={order === 'asc'}
        onclick={() => onSort(choice.field, 'asc')}
        class="grid min-h-input-height min-w-sort-direction place-items-center rounded-sm text-muted-foreground outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring aria-pressed:text-control-on"
      >
        <ArrowUpIcon aria-hidden="true" class="size-4" />
      </button>
      <button
        type="button"
        aria-label={choice.directionLabels?.desc ??
          `${choice.label}: ${t('primitives.listing.descending')}`}
        aria-pressed={order === 'desc'}
        onclick={() => onSort(choice.field, 'desc')}
        class="grid min-h-input-height min-w-sort-direction place-items-center rounded-sm text-muted-foreground outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring aria-pressed:text-control-on"
      >
        <ArrowDownIcon aria-hidden="true" class="size-4" />
      </button>
    </span>
  {/if}
</div>
