import type { ClassValue } from 'svelte/elements';

export interface SliderFieldProps {
  /** What the machine reports. The draft goes back to it whenever it changes. */
  value: number;
  /** Called once per settled value: on release, on Enter, on blur. */
  onCommit: (next: number) => void;
  /**
   * Called with `true` when the field comes to hold a typed figure outside
   * the range, and with `false` when it stops, by typing, the slider or a new
   * `value`. Nothing is committed meanwhile, so a caller that sends on its
   * own button holds that button back.
   */
  onRefusal?: ((refused: boolean) => void) | undefined;
  min: number;
  max: number;
  /** When supplied, the numeric field also snaps to this increment. */
  step?: number;
  /** Printed after the field, and part of both controls' accessible names. */
  unit: string;
  /** What is being set, `Chamber fan speed`. Names the slider and the field. */
  label: string;
  disabled?: boolean;
  class?: ClassValue | undefined;
}
