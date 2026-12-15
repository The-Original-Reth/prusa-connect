import { describe, expect, it, onTestFinished } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import { formatBytes } from '@prusa/connect-ui/i18n';

import {
  FractalStores,
  type FractalStoresClient,
  type StoreEntry,
} from '../../stores/fractal-stores.svelte';
import { FractalPrinters } from '../../stores/fractal-printers.svelte';
import SharedStores from './shared-stores.svelte';

const storeOf = (
  node: string,
  instance: string,
  stale = false,
  rootHash: string | null = `root-${node}`,
) => ({
  node,
  interface: 'ContentStore1',
  instance,
  status: stale ? ('STALE' as const) : ('OK' as const),
  updated_at: 1_793_700_000_000,
  props: { rootHash },
});

const listings: Record<string, StoreEntry[]> = {
  'root-hq': [
    { name: 'projects', kind: 'directory', size: 0, identity: 'projects' },
  ],
  projects: [
    { name: 'benchy.bgcode', kind: 'file', size: 2048, identity: 'benchy' },
  ],
  'root-hq/brno/zabovresky': [
    { name: 'jigs', kind: 'directory', size: 0, identity: 'jigs' },
  ],
};

const over = (items: ReturnType<typeof storeOf>[]): FractalStores => {
  const client: FractalStoresClient = {
    listFractalStores: () =>
      Promise.resolve({
        node: 'hq/brno',
        items,
        total: items.length,
        truncated: false,
      }),
    readFractalStoreListing: ({ path }) =>
      Promise.resolve({ ...path, entries: listings[path.identity] ?? [] }),
  };

  return new FractalStores(client);
};

const tree = () =>
  over([storeOf('hq', 'local'), storeOf('hq/brno/zabovresky', 'local', true)]);

describe('SharedStores', () => {
  it('says where every row is: server, storage and folder', async () => {
    await render(SharedStores, { props: { stores: tree() } });

    await expect
      .element(page.getByRole('heading', { name: 'Shared by other servers' }))
      .toBeVisible();
    await expect
      .element(page.getByRole('button', { name: 'projects' }))
      .toBeVisible();
    await expect
      .element(page.getByText('hq · local · /', { exact: true }))
      .toBeVisible();
  });

  it('opens a folder in place and goes back up the trail', async () => {
    await render(SharedStores, { props: { stores: tree() } });

    await page.getByRole('button', { name: 'projects' }).click();

    await expect.element(page.getByText('benchy.bgcode')).toBeVisible();
    await expect.element(page.getByText(formatBytes(2048))).toBeVisible();
    await expect.element(page.getByText('hq · local · projects')).toBeVisible();

    await page.getByRole('button', { name: 'All servers' }).click();

    await expect
      .element(page.getByRole('button', { name: 'jigs' }))
      .toBeVisible();
  });

  it('greys out a server not heard from, with when it last was', async () => {
    await render(SharedStores, { props: { stores: tree() } });

    await expect
      .element(page.getByText(/No report from hq\/brno\/zabovresky since/))
      .toBeVisible();
    await expect
      .element(page.getByRole('row').filter({ hasText: 'jigs' }))
      .toHaveAttribute('data-state', 'stale');
  });

  it('narrows the top to one server', async () => {
    await render(SharedStores, { props: { stores: tree() } });

    await page.getByRole('combobox', { name: 'Server' }).click();
    await page.getByRole('option', { name: 'hq', exact: true }).click();

    await expect
      .element(page.getByRole('button', { name: 'jigs' }))
      .not.toBeInTheDocument();
    await expect
      .element(page.getByRole('button', { name: 'projects' }))
      .toBeVisible();
  });

  it('says a store that has no listing yet is not empty', async () => {
    await render(SharedStores, {
      props: {
        stores: over([storeOf('hq', 'usb', false, null)]),
      },
    });

    await expect
      .element(page.getByRole('heading', { name: 'No shared folders to show' }))
      .toBeVisible();
    await expect
      .element(page.getByText('hq has not listed the folders of usb yet.'))
      .toBeVisible();
    expect(page.getByText('This folder is empty').query()).toBeNull();
  });

  it('offers no print without the printers', async () => {
    await render(SharedStores, { props: { stores: tree() } });

    await page.getByRole('button', { name: 'projects' }).click();

    await expect.element(page.getByText('benchy.bgcode')).toBeVisible();
    expect(
      page.getByRole('button', { name: 'Print benchy.bgcode' }).query(),
    ).toBeNull();
  });

  it('offers no print of a file whose server is not heard from', async () => {
    const stale = over([storeOf('hq', 'local', true)]);
    const printers = new FractalPrinters({
      listFractalInterfaces: () => Promise.reject(new Error('not called')),
      callFractalMethod: () => Promise.reject(new Error('not called')),
    });
    await render(SharedStores, { props: { stores: stale, printers } });

    await page.getByRole('button', { name: 'projects' }).click();

    await expect.element(page.getByText('benchy.bgcode')).toBeVisible();
    expect(
      page.getByRole('button', { name: 'Print benchy.bgcode' }).query(),
    ).toBeNull();
  });

  it('opens the print dialog for a print file, with the printers read', async () => {
    let reads = 0;
    const printers = new FractalPrinters({
      listFractalInterfaces: ({ path }) => {
        reads += 1;

        return Promise.resolve({
          node: path.path,
          items: [],
          total: 0,
          truncated: false,
        });
      },
      callFractalMethod: () => Promise.reject(new Error('not called')),
    });
    await render(SharedStores, { props: { stores: tree(), printers } });

    await page.getByRole('button', { name: 'projects' }).click();
    await page.getByRole('button', { name: 'Print benchy.bgcode' }).click();

    await expect
      .element(page.getByRole('dialog', { name: 'Print a shared file' }))
      .toBeVisible();
    expect(reads).toBe(1);
  });

  it('shows the word of the print button only where the list is wide', async () => {
    const printers = new FractalPrinters({
      listFractalInterfaces: () => Promise.reject(new Error('not called')),
      callFractalMethod: () => Promise.reject(new Error('not called')),
    });
    onTestFinished(() => page.viewport(414, 896));
    await page.viewport(1280, 800);
    await render(SharedStores, { props: { stores: tree(), printers } });
    await page.getByRole('button', { name: 'projects' }).click();
    const word = page
      .getByRole('button', { name: 'Print benchy.bgcode' })
      .getByText('Print', { exact: true });

    await expect.element(word).toBeVisible();

    await page.viewport(480, 800);

    await expect.element(word).not.toBeVisible();
  });

  it('says nothing is shared, which is not a failure', async () => {
    await render(SharedStores, { props: { stores: over([]) } });

    await expect
      .element(page.getByText('Nothing shared with this server'))
      .toBeVisible();
  });
});
