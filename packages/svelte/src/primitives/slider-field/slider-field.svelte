<!--
  A slider with the number beside it, typed as well as dragged. It sets a value
  on the machine, so the slider takes the primary tone.
-->
<script lang="ts">
  import { untrack } from 'svelte';

  import { INVALID_CONTROL } from '../field/variants';
  import Input from '../input/input.svelte';
  import Slider from '../slider/slider.svelte';
  import { outOfRange } from '../value-editor/out-of-range';
  import type { SliderFieldProps } from './types';

  /** A value being worked on, against the reading it was started from. */
  interface Draft {
    value: number;
    /** What stands in the field, once it says something the draft does not. */
    typed: string | null;
    /** The typed figure was handed in, with Enter or by leaving the field. */
    given: boolean;
  }

  let {
    value,
    onCommit,
    onRefusal,
    min,
    max,
    step,
    unit,
    label,
    disabled,
    class: className,
  }: SliderFieldProps = $props();

  const clamp = (next: number): number => Math.min(max, Math.max(min, next));

  // Every reading starts the draft afresh, and the handlers below write it,
  // so a refused figure lasts only until the next reading.
  let current = $derived<Draft>({ value, typed: null, given: false });
  const draft = $derived(current.value);
  const text = $derived(current.typed ?? String(draft));
  // Only a figure the person typed is refused. A reading the machine reports
  // outside the range is shown as it is.
  const typedFigure = $derived(
    current.typed === null ? Number.NaN : Number.parseFloat(current.typed),
  );
  const refusal = $derived(
    outOfRange(typedFigure, { min, max, unit }, !current.given),
  );
  const refused = $derived(typedFigure < min || typedFigure > max);
  const id = $props.id();
  const errorId = `${id}-error`;

  const commitTyped = (): void => {
    if (current.typed === null) return;
    if (refused) {
      current = { ...current, given: true };
      return;
    }
    const snapped =
      step === undefined
        ? typedFigure
        : Number(
            (min + Math.round((typedFigure - min) / step) * step).toPrecision(
              12,
            ),
          );
    // A step can land past an end that is not on the step's grid.
    const next = Number.isFinite(snapped) ? clamp(snapped) : value;
    current = { value: next, typed: null, given: false };
    if (next !== value) onCommit(next);
  };

  // The caller hears every change, including the end a new reading brings.
  $effect(() => {
    const now = refused;
    untrack(() => onRefusal?.(now));
  });
</script>

<div data-slot="slider-field" class={['flex flex-col gap-2', className]}>
  <div class="flex items-center gap-3">
    <Slider
      type="single"
      value={draft}
      onValueChange={(next: number) => {
        current = { value: next, typed: null, given: false };
      }}
      onValueCommit={(next: number) => {
        onCommit(next);
      }}
      {min}
      {max}
      step={step ?? 1}
      disabled={disabled ?? false}
      aria-label={label}
      tone="primary"
      class="min-w-24 flex-1"
    />
    <!-- `inputmode="numeric"` and `type="number"`. -->
    <div class="flex shrink-0 items-center gap-1">
      <div class="w-32">
        <Input
          type="number"
          inputmode="numeric"
          value={text}
          {min}
          {max}
          {step}
          {disabled}
          aria-label={`${label}, ${unit}`}
          oninput={(event: Event & { currentTarget: HTMLInputElement }) => {
            current = {
              value: draft,
              typed: event.currentTarget.value,
              given: false,
            };
          }}
          onblur={commitTyped}
          onkeydown={(event: KeyboardEvent) => {
            if (event.key !== 'Enter') return;
            event.preventDefault();
            commitTyped();
          }}
          aria-invalid={refusal === undefined ? undefined : true}
          aria-describedby={refusal === undefined ? undefined : errorId}
          class={[
            'text-right font-mono tabular-nums',
            refusal !== undefined && INVALID_CONTROL,
          ]}
        />
      </div>
      <span aria-hidden="true" class="text-sm text-muted-foreground"
        >{unit}</span
      >
    </div>
  </div>
  {#if refusal !== undefined}
    <!-- eslint-disable no-restricted-syntax -- the field announces its own refusal, as Field does -->
    <p id={errorId} role="alert" class="text-sm text-destructive-text">
      {refusal}
    </p>
    <!-- eslint-enable no-restricted-syntax -->
  {/if}
</div>
