import { describe, expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import { expectNoViolations } from '../../test/axe';
import PrinterFrame from './printer-frame.svelte';
import type { CameraFeed } from '../printer-cameras';
import type { PrinterRow } from './types';

// A picture that loads, because a still is drawn only once it has.
const GIF =
  'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7';

const FEED: CameraFeed = {
  camera: {
    name: 'bed-cam',
    type: 'push',
    device_id: 'p1',
    formats: ['jpeg', 'mjpeg'],
    serving: true,
    snapshot: true,
    stream: true,
    watch: false,
  },
  pictures: { still: GIF, live: `${GIF}#live` },
};

const row = (over: Partial<PrinterRow> = {}): PrinterRow => ({
  id: 'p1',
  name: 'MK4S #1234',
  model: 'MK4S',
  artwork: 'mk4s',
  state: 'PRINTING',
  tier: 'normal',
  jobName: 'bracket.bgcode',
  progress: 42,
  nozzle: 215,
  nozzleTarget: 230,
  bed: 60,
  bedTarget: 60,
  chamber: undefined,
  chamberTarget: undefined,
  material: 'PETG',
  statusNote: undefined,
  statusAction: undefined,
  severity: undefined,
  retired: undefined,
  removable: true,
  detailHref: '/printers/p1',
  ...over,
});

describe('PrinterFrame', () => {
  it('draws the printer itself when there is no camera', async () => {
    const { container } = await render(PrinterFrame, { props: { row: row() } });

    // The reference draws the machine, never an empty grey box.
    expect(container.querySelector('[data-slot="printer-icon"]')).not.toBe(
      null,
    );
  });

  it('writes the percent in the job footer', async () => {
    await render(PrinterFrame, { props: { row: row() } });

    await expect.element(page.getByText('42%')).toBeVisible();
    expect(
      document.querySelector('[data-slot="printer-frame-job"]')?.textContent,
    ).toContain('42%');
    expect(
      document.querySelector('[data-slot="printer-frame-pictures"]')
        ?.textContent,
    ).not.toContain('42%');
  });

  it('writes no percentage for a printer reporting no progress', async () => {
    const { container } = await render(PrinterFrame, {
      props: { row: row({ progress: null, state: 'IDLE' }) },
    });

    expect(
      container.querySelector('[data-slot="printer-frame-progress"]'),
    ).toBe(null);
  });

  it('has nothing axe refuses', async () => {
    const { container } = await render(PrinterFrame, { props: { row: row() } });

    await expectNoViolations(container);
  });
});

describe('PrinterFrame with a camera', () => {
  it('draws the whole still frame, named after the printer', async () => {
    await render(PrinterFrame, { props: { row: row(), camera: FEED } });

    // The alt names the printer, because a wall of frames is a wall of
    // pictures that otherwise read the same to a screen reader.
    const picture = page.getByRole('img', { name: /MK4S #1234/ });
    await expect.element(picture).toHaveAttribute('src', GIF);
    await expect.element(picture).toHaveClass(/object-contain/);
  });

  it('plays the live view from the tile', async () => {
    await render(PrinterFrame, { props: { row: row(), camera: FEED } });

    await page.getByRole('button', { name: 'Play bed-cam live' }).click();

    await expect
      .element(page.getByRole('button', { name: 'Stop bed-cam' }))
      .toBeInTheDocument();
  });

  // The name's link stretches over the frame. A point is read with
  // elementFromPoint because a click on the picture lands on whatever is drawn
  // on top there, which is what a person gets.
  it('opens the printer from the picture and from the footer', async () => {
    const { container } = await render(PrinterFrame, {
      props: { row: row(), camera: FEED },
    });
    await expect
      .element(page.getByRole('img', { name: /MK4S #1234/ }))
      .toBeVisible();

    const linkAt = (element: Element | null, dx: number, dy: number) => {
      const box = element!.getBoundingClientRect();
      return document
        .elementFromPoint(box.left + dx, box.top + dy)
        ?.closest('a')
        ?.getAttribute('href');
    };
    const pictures = container.querySelector(
      '[data-slot="printer-frame-pictures"]',
    );
    const job = container.querySelector('[data-slot="printer-frame-job"]');
    expect(linkAt(pictures, 8, 8)).toBe('/printers/p1');
    expect(linkAt(job, 2, 2)).toBe('/printers/p1');
  });

  it('keeps the camera buttons above the link', async () => {
    await render(PrinterFrame, { props: { row: row(), camera: FEED } });
    const play = page
      .getByRole('button', { name: 'Play bed-cam live' })
      .element();
    const box = play.getBoundingClientRect();

    const hit = document.elementFromPoint(
      box.left + box.width / 2,
      box.top + box.height / 2,
    );
    expect(hit?.closest('button')).toBe(play);
  });

  it('draws the artwork and no camera for a printer with none', async () => {
    await render(PrinterFrame, { props: { row: row() } });

    expect(page.getByRole('button', { name: /bed-cam/ }).elements()).toEqual(
      [],
    );
  });

  it('has no accessibility violation with a frame on it', async () => {
    const { container } = await render(PrinterFrame, {
      props: { row: row(), camera: FEED },
    });

    await expectNoViolations(container);
  });
});

describe('PrinterFrame camera group', () => {
  it('shows both angles with one printer identity and one progress value', async () => {
    const rear: CameraFeed = {
      ...FEED,
      camera: { ...FEED.camera, name: 'rear-cam' },
    };
    const { container } = await render(PrinterFrame, {
      props: { row: row(), cameras: [FEED, rear] },
    });
    await expect
      .element(page.getByRole('img', { name: /bed-cam/ }))
      .toBeVisible();
    await expect
      .element(page.getByRole('img', { name: /rear-cam/ }))
      .toBeVisible();
    expect(container.querySelectorAll('[data-camera-name]').length).toBe(2);
    expect(
      container.querySelectorAll('[data-slot="printer-frame-progress"]').length,
    ).toBe(1);
    expect(container.querySelectorAll('h2').length).toBe(1);
    await expectNoViolations(container);
  });
});
