import { describe, expect, it } from 'vitest';

import { fakeDevice } from '../test/fakes';
import {
  activeOf,
  homeOn,
  homePrinterOf,
  homeShapeFor,
  homesOffered,
} from './home-shape';

describe('homeShapeFor', () => {
  it('is personal for one or two printers under auto', () => {
    for (const printerCount of [1, 2]) {
      expect(
        homeShapeFor({ preference: 'auto', dashboards: true, printerCount }),
      ).toBe('personal');
    }
  });

  it('is the fleet for none, or three and more, under auto', () => {
    for (const printerCount of [0, 3, 40]) {
      expect(
        homeShapeFor({ preference: 'auto', dashboards: true, printerCount }),
      ).toBe('fleet');
    }
  });

  it('waits for the count under auto', () => {
    expect(
      homeShapeFor({
        preference: 'auto',
        dashboards: true,
        printerCount: undefined,
      }),
    ).toBeUndefined();
  });

  it('is the fleet for the other choices, whatever the count', () => {
    for (const preference of ['dashboard', 'all-printers'] as const) {
      for (const printerCount of [undefined, 0, 1, 2, 9]) {
        expect(
          homeShapeFor({ preference, dashboards: true, printerCount }),
        ).toBe('fleet');
      }
    }
  });

  it('reads the dashboard as auto on a server without dashboards', () => {
    expect(
      homeShapeFor({
        preference: 'dashboard',
        dashboards: false,
        printerCount: 1,
      }),
    ).toBe('personal');
  });
});

describe('homeOn', () => {
  it('reads the dashboard as automatic on a server without dashboards', () => {
    expect(homeOn('dashboard', false)).toBe('auto');
    expect(homeOn('dashboard', true)).toBe('dashboard');
  });

  it('keeps every other choice as it is', () => {
    expect(homeOn('auto', false)).toBe('auto');
    expect(homeOn('all-printers', false)).toBe('all-printers');
  });
});

describe('homesOffered', () => {
  it('leaves the dashboard out where there are none', () => {
    expect(homesOffered(true)).toEqual(['dashboard', 'auto', 'all-printers']);
    expect(homesOffered(false)).toEqual(['auto', 'all-printers']);
  });
});

describe('homePrinterOf', () => {
  it('opens the remembered printer while it is in the fleet', () => {
    expect(homePrinterOf(['a', 'b'], 'b')).toBe('b');
  });

  it('opens the first printer when the remembered one is gone or unset', () => {
    expect(homePrinterOf(['a', 'b'], 'gone')).toBe('a');
    expect(homePrinterOf(['a', 'b'], undefined)).toBe('a');
  });

  it('has no printer in an empty fleet', () => {
    expect(homePrinterOf([], 'a')).toBeUndefined();
  });
});

describe('activeOf', () => {
  it('leaves out the retired printers', () => {
    const retired = {
      ...fakeDevice('a', 'A'),
      retired: { at: '2026-12-01T00:00:00Z', reason: 'ownership_changed' },
    };

    expect(
      activeOf([retired, fakeDevice('b', 'B')]).map(({ id }) => id),
    ).toEqual(['b']);
  });
});
