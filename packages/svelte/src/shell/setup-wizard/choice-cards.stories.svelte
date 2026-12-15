<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import ChoiceCards from './choice-cards.svelte';

  const { Story } = defineMeta({
    title: 'Parts/Setup Wizard/Choice Cards',
    component: ChoiceCards,
  });

  const options = [
    { value: 'one', title: 'One printer', note: 'A single machine on a desk.' },
    { value: 'many', title: 'A farm', note: 'Many machines in one room.' },
  ] as const;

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
  <ChoiceCards label="Setup" value="one" {options} {onchange} />
</Story>

<Story name="Checked And Focused" asChild play={focusChecked}>
  <ChoiceCards label="Setup" value="many" {options} {onchange} />
</Story>
