// What the printers home is, read from the facts the app already holds.
import {
  activeOf,
  homePrinterOf,
  homeShapeFor,
  type HomeShape,
} from '@prusa/connect-ui/domain';

import type { AppContext } from './screens';

type HomeFacts = Pick<AppContext, 'fleet' | 'preferences' | 'settings'>;

/**
 * Whether the printers home is a printer's page or the fleet. `undefined`
 * while the fleet is being read. A fleet that could not be read is the
 * fleet's shape, because the printers list is the page that says why.
 */
export const homeShapeOf = ({
  fleet,
  preferences,
  settings,
}: HomeFacts): HomeShape | undefined => {
  if (!fleet.loaded && fleet.error !== undefined) return 'fleet';

  return homeShapeFor({
    preference: preferences.home,
    dashboards: settings.dashboards,
    printerCount: fleet.loaded ? activeOf(fleet.devices).length : undefined,
  });
};

/** The printer a personal home opens. */
export const homePrinterIn = ({
  fleet,
  preferences,
}: Pick<AppContext, 'fleet' | 'preferences'>): string | undefined =>
  homePrinterOf(
    activeOf(fleet.devices).map((device) => device.id),
    preferences.printer,
  );
