import type { ModuleHost } from '@prusa/connect-ui/slots';

/** The same options for the preview shortcut and detailed settings. */
export const snapshotIntervals = (
  chosen: number,
  moduleDefault: number | undefined,
  t: ModuleHost['t'],
) => {
  const offered = [0, 10, 30, 60, 120, 240, 255];
  const values = offered.includes(chosen)
    ? offered
    : [...offered, chosen].sort((a, b) => a - b);
  return values.map((seconds) => {
    let label = t('buddy3d.seconds', { seconds });
    if (seconds === 0)
      label = t('buddy3d.intervalDefault', { seconds: moduleDefault ?? 0 });
    if (seconds === 255) label = t('buddy3d.intervalOff');
    return { value: String(seconds), label };
  });
};
