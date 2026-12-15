// Install and update take an organization administrator. A person who manages
// the module's kind and is no such administrator sees them greyed.
import { describe, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import type { ModuleCatalogue } from '../../stores/module-catalogue.svelte';
import type { ExtensionRow } from '../rows';
import ExtensionActions from './extension-actions.svelte';

const rowOf = (state: 'available' | 'update'): ExtensionRow =>
  ({
    key: 'k',
    module: 'github.com/acme/spools',
    title: 'Spools',
    summary: '',
    author: '',
    source: 'marketplace',
    state,
    kind: 'sink',
    version: '1.0.0',
    platforms: [],
    permissions: [],
    pages: [],
    offer: { module: 'github.com/acme/spools' },
  }) as unknown as ExtensionRow;

const catalogueOf = (mayAdministerOrg: boolean): ModuleCatalogue =>
  ({
    mayConfigure: () => true,
    mayAdministerOrg,
    modulesOn: true,
    safeMode: false,
    acting: undefined,
    switching: false,
    writing: undefined,
  }) as unknown as ModuleCatalogue;

describe('the actions of an extension', () => {
  for (const [state, part] of [
    ['available', 'install'],
    ['update', 'update'],
  ] as const) {
    it(`greys ${part} for a kind manager who is no organization administrator`, async () => {
      const ask = vi.fn();
      await render(ExtensionActions, {
        props: {
          row: rowOf(state),
          catalogue: catalogueOf(false),
          go: vi.fn(),
          ask,
        },
      });

      const button = page.getByRole('button', { name: new RegExp(part, 'i') });
      await expect.element(button).toBeDisabled();
    });

    it(`offers ${part} to an organization administrator`, async () => {
      const ask = vi.fn();
      await render(ExtensionActions, {
        props: {
          row: rowOf(state),
          catalogue: catalogueOf(true),
          go: vi.fn(),
          ask,
        },
      });

      await page.getByRole('button', { name: new RegExp(part, 'i') }).click();
      expect(ask).toHaveBeenCalledWith(expect.anything(), part);
    });
  }
});
