/** Packs the current page's camera groups into few rows, without splitting a printer. */
export const packCameraRows = <T>(
  rows: readonly T[],
  columns: number,
  cameraCount: (row: T) => number,
): readonly T[] => {
  if (!Number.isInteger(columns) || columns <= 1) return rows;
  const groups = rows.map((row, index) => ({
    row,
    index,
    count: cameraCount(row),
  }));
  const cameras = groups
    .filter(({ count }) => count > 0)
    .map((group) => ({ ...group, span: Math.min(columns, group.count) }))
    .sort((a, b) => b.span - a.span || a.index - b.index);
  if (cameras.length === 0) return rows;
  type Group = (typeof cameras)[number];
  const greedy: { free: number; groups: Group[] }[] = [];
  for (const group of cameras) {
    let bin = greedy.find(({ free }) => free >= group.span);
    if (!bin) {
      bin = { free: columns, groups: [] };
      greedy.push(bin);
    }
    bin.groups.push(group);
    bin.free -= group.span;
  }
  // ponytail: first fit, widest first, is not always the fewest rows; an
  // exact search grows exponentially with the page, so it waits for a page
  // where the difference shows.
  const packed = greedy.map(({ groups }) => groups);
  return [
    ...packed.flatMap((bin) =>
      bin.sort((a, b) => a.index - b.index).map(({ row }) => row),
    ),
    ...groups.filter(({ count }) => count === 0).map(({ row }) => row),
  ];
};
