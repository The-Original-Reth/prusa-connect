import { describe, expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import { expectNoViolations } from '../../test/axe';
import MqttBlock from './mqtt-block.svelte';
import { SetupDraft } from './setup-draft.svelte';
import { addWizardTexts } from './texts';

addWizardTexts();

const draftWith = (mqttOn: boolean): SetupDraft => {
  const draft = new SetupDraft(null, null);
  draft.mqttOn = mqttOn;

  return draft;
};

describe('MqttBlock', () => {
  it('asks to read every printer and ticks nothing for the person', async () => {
    const draft = draftWith(true);
    const { container } = await render(MqttBlock, {
      props: { draft, showErrors: false },
    });

    const box = page.getByRole('checkbox', {
      name: 'Allow this to read all my printers',
    });
    await expect.element(box).toBeVisible();
    await expect.element(box).not.toBeChecked();
    await expect
      .element(page.getByText(/sends nothing about your printers/u))
      .toBeVisible();
    expect(draft.mqttRead).toBe(false);
    // A screen reader says what the box does after its name.
    await expect
      .element(box)
      .toHaveAccessibleDescription(/sends nothing about your printers/u);
    await expectNoViolations(container);
  });

  it('keeps the person’s tick in the draft, and takes it back', async () => {
    const draft = draftWith(true);
    await render(MqttBlock, { props: { draft, showErrors: false } });

    const box = page.getByRole('checkbox', {
      name: 'Allow this to read all my printers',
    });
    await box.click();
    expect(draft.mqttRead).toBe(true);

    await box.click();
    expect(draft.mqttRead).toBe(false);
  });

  it('offers no permission until the broker is switched on', async () => {
    await render(MqttBlock, {
      props: { draft: draftWith(false), showErrors: false },
    });

    expect(
      page
        .getByRole('checkbox', { name: 'Allow this to read all my printers' })
        .elements(),
    ).toHaveLength(0);
  });
});
