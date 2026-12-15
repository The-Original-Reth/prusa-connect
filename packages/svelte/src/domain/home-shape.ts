// Whether the app opens on one printer's page or on the fleet: a one-person
// setup and a farm answer differently.

import type { Device } from './command';

/**
 * What the reader asked for: the dashboard, `auto` being "read the count", or
 * the list (ADR-20261008-sww rule 13).
 */
export type HomePreference = 'dashboard' | 'auto' | 'all-printers';

/** What the printers home is: one printer's page, or the fleet. */
export type HomeShape = 'personal' | 'fleet';

export const HOME_PREFERENCES: readonly HomePreference[] = [
  'dashboard',
  'auto',
  'all-printers',
];

/** The printers a home counts and opens: every one the fleet holds that is not retired. */
export const activeOf = (devices: readonly Device[]): Device[] =>
  devices.filter((device) => device.retired === undefined);

/** The most printers that still read as one person's own. */
const PERSONAL_MOST = 2;

/** The choices a server offers: the dashboard only where dashboards exist. */
export const homesOffered = (dashboards: boolean): readonly HomePreference[] =>
  dashboards
    ? HOME_PREFERENCES
    : HOME_PREFERENCES.filter((choice) => choice !== 'dashboard');

/**
 * The home a reader gets on this server. A server that leaves dashboards out
 * reads the dashboard as `auto`, so a reader who chose it on another server
 * still lands somewhere that exists (ADR-20261008-sww).
 */
export const homeOn = (
  preference: HomePreference,
  dashboards: boolean,
): HomePreference =>
  preference === 'dashboard' && !dashboards ? 'auto' : preference;

/**
 * Whether the printers home is a printer's page or the fleet. `undefined`
 * while the count is not known, so a caller waits instead of guessing.
 */
export const homeShapeFor = ({
  preference,
  dashboards,
  printerCount,
}: {
  preference: HomePreference;
  dashboards: boolean;
  printerCount: number | undefined;
}): HomeShape | undefined => {
  if (homeOn(preference, dashboards) !== 'auto') return 'fleet';
  if (printerCount === undefined) return undefined;
  return printerCount >= 1 && printerCount <= PERSONAL_MOST
    ? 'personal'
    : 'fleet';
};

/** The printer a personal home opens: the remembered one while it is still in the fleet, else the first. */
export const homePrinterOf = (
  ids: readonly string[],
  remembered: string | undefined,
): string | undefined =>
  remembered !== undefined && ids.includes(remembered) ? remembered : ids[0];
