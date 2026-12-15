import { describe, expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import ListingSort from './listing-sort.svelte';
import type { ListingSortProps } from './types';

const CHOICES: ListingSortProps['choices'] = [
  { field: 'modified', label: 'Modified', order: 'desc' },
  { field: 'name', label: 'Name', order: 'asc' },
];

const draw = async (props: Partial<ListingSortProps> = {}) => {
  const picked: [string, string][] = [];
  await render(ListingSort, {
    props: {
      choices: CHOICES,
      field: 'modified',
      order: 'desc',
      onSort: (field: string, order: string) => picked.push([field, order]),
      ...props,
    },
  });
  return picked;
};

describe('ListingSort', () => {
  it('starts a field picked from the menu in its own direction', async () => {
    const picked = await draw();

    await page.getByRole('combobox', { name: 'Sort by' }).click();
    await page.getByRole('option', { name: 'Name' }).click();

    expect(picked).toEqual([['name', 'asc']]);
  });

  it('presses the button of the direction shown, and reports the other', async () => {
    const picked = await draw();

    await expect
      .element(page.getByRole('button', { name: 'Modified: Descending' }))
      .toHaveAttribute('aria-pressed', 'true');
    await expect
      .element(page.getByRole('button', { name: 'Modified: Ascending' }))
      .toHaveAttribute('aria-pressed', 'false');

    await page.getByRole('button', { name: 'Modified: Ascending' }).click();
    expect(picked).toEqual([['modified', 'asc']]);
  });

  it('draws no direction for a field no choice names', async () => {
    await draw({ field: 'gone' });

    await expect
      .element(page.getByRole('button', { name: /Ascending/ }))
      .not.toBeInTheDocument();
  });
});
