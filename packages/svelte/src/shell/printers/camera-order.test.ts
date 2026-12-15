import { describe, expect, it } from 'vitest';
import { packCameraRows } from './camera-order';
const pack = (sizes: number[], columns: number) =>
  packCameraRows(
    sizes.map((size, id) => ({ size, id })),
    columns,
    (row) => row.size,
  );
describe('camera row order', () => {
  it('fills four columns instead of leaving a gap before a two-camera printer', () => {
    const rows = pack([1, 1, 1, 2, 0, 0], 4);
    expect(rows.map((row) => row.id)).toEqual([0, 1, 3, 2, 4, 5]);
    expect(rows.slice(0, 3).reduce((sum, row) => sum + row.size, 0)).toBe(4);
  });
  it('fills all rows when a complete packing exists', () => {
    const packed = packCameraRows([1, 1, 2, 2, 3, 3], 4, (size) => size);
    let used = 0;
    let full = 0;
    for (const size of packed) {
      expect(used + size).toBeLessThanOrEqual(4);
      used += size;
      if (used === 4) {
        full++;
        used = 0;
      }
    }
    expect(full).toBe(3);
    expect(used).toBe(0);
  });
  it('preserves every printer, camera priority and the single-column order', () => {
    for (const columns of [1, 2, 3, 4]) {
      const rows = pack([1, 2, 0, 3, 0], columns);
      expect(new Set(rows.map((row) => row.id)).size).toBe(5);
      if (columns > 1)
        expect(rows.slice(-2).map((row) => row.id)).toEqual([2, 4]);
    }
    expect(pack([1, 2, 0, 3, 0], 1).map((row) => row.id)).toEqual([
      0, 1, 2, 3, 4,
    ]);
  });
  it('handles groups wider than the grid and impossible full rows', () => {
    expect(pack([5, 2, 2], 3).map((row) => row.id)).toEqual([0, 1, 2]);
    expect(pack([], 4)).toEqual([]);
  });
});
