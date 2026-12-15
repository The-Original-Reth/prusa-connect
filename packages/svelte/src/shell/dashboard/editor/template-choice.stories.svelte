<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import type { DashboardTemplate } from '../../../domain';
  import TemplateChoice from './template-choice.svelte';

  const { Story } = defineMeta({
    title: 'Parts/Dashboard/Template Choice',
    component: TemplateChoice,
  });

  const onchange = (): void => undefined;

  /** Moves focus to the checked radio, the way a keyboard reader arrives. */
  const focusChecked = ({
    canvasElement,
  }: {
    canvasElement: HTMLElement;
  }): void => {
    canvasElement
      .querySelector<HTMLElement>('[role="radio"][aria-checked="true"]')
      ?.focus();
  };
</script>

<Story name="Checked" asChild>
  <TemplateChoice value={'farm' satisfies DashboardTemplate} {onchange} />
</Story>

<Story name="Checked And Focused" asChild play={focusChecked}>
  <TemplateChoice value={'wall' satisfies DashboardTemplate} {onchange} />
</Story>
