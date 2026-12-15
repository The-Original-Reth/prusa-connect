<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import ListingSort from './listing-sort.svelte';

  const { Story } = defineMeta({
    title: 'Primitives/Listing Sort',
    component: ListingSort,
    args: {
      choices: [
        { field: 'modified', label: 'Modified', order: 'desc' },
        { field: 'name', label: 'Name', order: 'asc' },
        { field: 'size', label: 'Size', order: 'desc' },
      ],
      field: 'modified',
      order: 'desc',
      onSort: () => undefined,
    },
  });
</script>

<Story name="Descending" />

<Story name="Ascending" args={{ field: 'name', order: 'asc' }} />

<!-- A field no choice names, such as one a newer server dropped. -->
<Story name="No Field Chosen" args={{ field: undefined }} />
