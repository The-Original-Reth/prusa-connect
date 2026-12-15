import { formatNumber, t } from '../../i18n';

/** The range a typed figure is held to, and the unit written after it. */
export interface FigureRange {
  min: number;
  max: number;
  unit: string;
}

/**
 * What a typed figure outside its range is told, or `undefined` when there is
 * nothing to say. More digits can still lift a figure over the floor, so the
 * floor is named only once `typing` is over. A figure over the ceiling stays
 * over it, so the ceiling is named at once. `NaN`, an empty field, is neither.
 *
 * The catalogue is read on every call, so a caller wraps this in a `$derived`
 * and a change of language rewrites the sentence (frontend-i18n.md rule 1).
 */
export const outOfRange = (
  figure: number,
  { min, max, unit }: FigureRange,
  typing: boolean,
): string | undefined => {
  if (figure > max)
    return t('primitives.outOfRange.above', { max: formatNumber(max), unit });
  if (figure < min && !typing)
    return t('primitives.outOfRange.below', { min: formatNumber(min), unit });
  return undefined;
};
