// Two cameras drawn small on one screen share one camera settings store, as
// on the Printers page and a dashboard. A refused save is said beside the
// camera that asked for it and nowhere else.
import { describe, expect, it } from 'vitest';
import { page, userEvent, type Locator } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import { CameraSettings, type Camera } from '@prusa/connect-ui/data';

import { json, problem, stubClient } from '../../test/stub';
import CameraWorkspace from './camera-workspace.svelte';

const PRINTER = 'pmk4s0000000000000000001';

const declared = (name: string) => ({
  name,
  type: 'mjpeg',
  config: { printer: PRINTER, snapshot_url: `http://cams.test/${name}.jpg` },
  version: '1',
});

const listed = (name: string): Camera => ({
  name,
  type: 'mjpeg',
  device_id: PRINTER,
  formats: ['jpeg'],
  serving: true,
  snapshot: true,
  stream: false,
  watch: false,
});

const drawn = async (settings: CameraSettings, name: string) => {
  const { container } = await render(CameraWorkspace, {
    props: {
      feed: { camera: listed(name), pictures: { still: undefined } },
      settings,
      pushUrlOf: (camera: string) => `/api/v1/cameras/${camera}/snapshot`,
      go: () => undefined,
    },
  });

  return page.elementLocator(container);
};

/** Opens the camera in full screen and then its settings. */
const settingsOf = async (workspace: Locator, name: string) => {
  await workspace
    .getByRole('button', { name: 'Full screen', exact: true })
    .click();
  const stage = page.getByRole('dialog', { name });
  await stage.getByRole('button', { name: 'Camera settings' }).click();

  return stage.getByRole('dialog', { name: 'Camera settings' });
};

const saveIn = async (panel: Locator, address: string) => {
  await panel.getByLabelText('Snapshot address').fill(address);
  await panel.getByRole('button', { name: 'Save' }).click();
};

/** Closes the settings, then full screen. */
const closeBoth = async (): Promise<void> => {
  await userEvent.keyboard('{Escape}');
  await userEvent.keyboard('{Escape}');
  await expect.element(page.getByRole('dialog')).not.toBeInTheDocument();
};

describe('the camera workspace', () => {
  it('says a refused save beside its own camera only', async () => {
    const { client } = stubClient({
      'GET /api/v1/camera-settings': json(200, {
        items: [declared('door-a'), declared('door-b')],
      }),
      'GET /api/v1/camera-types': json(200, { items: [] }),
      'POST /api/v1/access/check': json(200, { allowed: true }),
      'PUT /api/v1/cameras/door-a': json(200, declared('door-a')),
      'PUT /api/v1/cameras/door-b': problem(
        409,
        'core.resource/VERSION_CONFLICT',
      ),
    });
    const settings = new CameraSettings(client);
    await settings.load();

    const first = await drawn(settings, 'door-a');
    const second = await drawn(settings, 'door-b');

    const panelA = await settingsOf(first, 'door-a');
    await saveIn(panelA, 'http://cams.test/a-new.jpg');
    await expect.poll(() => settings.pending).toBeUndefined();
    await expect.element(panelA.getByRole('alert')).not.toBeInTheDocument();
    await closeBoth();

    const panelB = await settingsOf(second, 'door-b');
    await saveIn(panelB, 'http://cams.test/b-new.jpg');
    await expect.poll(() => settings.failed).toBe('save');
    await expect.element(panelB.getByRole('alert')).toBeVisible();
    await closeBoth();

    const again = await settingsOf(first, 'door-a');
    await expect.element(again).toBeVisible();
    await expect.element(again.getByRole('alert')).not.toBeInTheDocument();
  });
});
