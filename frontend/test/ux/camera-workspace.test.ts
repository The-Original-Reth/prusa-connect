// A camera opened in full from the Cameras view of the printers page fills
// the window from its top left corner. The dialog it opens in is centred on
// the window, and the workspace takes that centring off. Left on, it puts the
// camera's top left corner at the middle of the window, and only the built
// app's styles show it.
import type { Browser } from 'playwright';
import { afterAll, beforeAll, expect, inject, it } from 'vitest';

import { launch, open } from './measure.ts';

const url = inject('uxBaseUrl');

let browser: Browser;

beforeAll(async () => {
  browser = await launch();
});

afterAll(async () => {
  await browser.close();
});

it.each([
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
])(
  'the camera workspace fills a $width x $height window',
  async ({ width, height }) => {
    const sheet = await open(browser, url, '/printers', { width, height });
    try {
      await sheet.page.getByRole('radio', { name: 'Cameras' }).click();
      await sheet.page
        .getByRole('button', { name: 'Full screen', exact: true })
        .first()
        .click();

      const workspace = sheet.page.locator('[data-camera-workspace]');
      await workspace.waitFor({ state: 'visible' });
      // The dialog scales in when it opens, so it is read once that is done.
      await workspace.evaluate((element) =>
        Promise.all(
          element.getAnimations({ subtree: true }).map((one) => one.finished),
        ),
      );

      const box = await workspace.evaluate((element) => {
        const { x, y, width, height } = element.getBoundingClientRect();

        return { x, y, width, height };
      });
      expect(box).toEqual({ x: 0, y: 0, width, height });
    } finally {
      await sheet.close();
    }
  },
);
