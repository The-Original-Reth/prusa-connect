/**
 * The red edge of a control that holds a wrong value. The `aria-invalid`
 * selector outscores the control's resting `border-input`, so the paint lands
 * without `!important`.
 */
export const INVALID_CONTROL =
  'aria-invalid:border-destructive aria-invalid:focus-visible:ring-destructive';
