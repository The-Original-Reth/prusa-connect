import { expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import AppAt from './story-app-at.svelte';

it('follows a module history action while keeping the preview document URL', async () => {
  const documentPath = location.pathname;
  const original = location.href;
  const preview = new URL(original);
  preview.searchParams.set('id', 'storybook-test');
  preview.searchParams.set('globals', 'theme:dark');
  preview.searchParams.set('viewMode', 'story');
  history.replaceState(null, '', preview);
  const view = await render(AppAt, { props: { path: '/settings/account' } });
  try {
    await expect.element(page.getByLabelText('Current password')).toBeVisible();
    history.pushState(null, '', '/settings/appearance?from=module');
    window.dispatchEvent(new PopStateEvent('popstate'));
    await expect
      .element(page.getByRole('radio', { name: 'Dark', exact: true }))
      .toBeVisible();
    expect(location.pathname).toBe(documentPath);
    expect(new URLSearchParams(location.search).get('from')).toBe('module');
    history.pushState(null, '', documentPath + '?tab=jobs');
    window.dispatchEvent(new PopStateEvent('popstate'));
    await expect
      .element(page.getByRole('radio', { name: 'Dark', exact: true }))
      .toBeVisible();
    const params = new URLSearchParams(location.search);
    expect(params.get('tab')).toBe('jobs');
    expect(params.has('from')).toBe(false);
    expect(params.get('id')).toBe('storybook-test');
    expect(params.get('globals')).toBe('theme:dark');
    expect(params.get('viewMode')).toBe('story');
  } finally {
    await view.unmount();
    history.replaceState(null, '', original);
  }
});
