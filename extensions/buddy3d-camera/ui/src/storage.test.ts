import { describe, expect, it } from 'vitest';
import type { PairedCamera } from './api';
import {
  capacity,
  cardStatusHealthy,
  sdStateKey,
  storageOf,
  storageReading,
  timelapseReadyOf,
} from './storage';

type Card = NonNullable<NonNullable<PairedCamera['status']>['sd_card']>;
const paired = (card?: Card): PairedCamera => ({
  name: 'camera',
  printer: 'printer',
  created: '2026-11-22T00:00:00Z',
  bound: true,
  pairing_closed: false,
  connected: true,
  settings: { snapshot_interval: 30 },
  ...(card === undefined ? {} : { status: { sd_card: card } }),
});
describe('camera SD capacity', () => {
  it('keeps missing, invalid and absent-card readings unknown', () => {
    for (const card of [
      undefined,
      { detected: false, size: 100, free: 80 },
      { detected: true, size: NaN, free: -1, used: Infinity },
    ]) {
      expect(storageOf(paired(card))).toMatchObject({
        total: undefined,
        free: undefined,
        used: undefined,
        percent: undefined,
      });
    }
  });
  it('preserves zero free space and derives used capacity', () => {
    expect(
      storageOf(paired({ detected: true, size: 100, free: 0 })),
    ).toMatchObject({ total: 100, free: 0, used: 100, percent: 100 });
  });
  it('derives from one valid reading and refuses impossible combinations', () => {
    expect(
      storageOf(paired({ detected: true, size: 100, free: 101, used: 5 })),
    ).toMatchObject({ free: 95, used: 5, percent: 5 });
    expect(
      storageOf(paired({ detected: true, size: 100, free: 90, used: 90 })),
    ).toMatchObject({ free: undefined, used: undefined, percent: undefined });
    expect(
      storageOf(paired({ detected: true, size: 100, used: 101 })),
    ).toMatchObject({ free: undefined, used: undefined, percent: undefined });
  });
  it('warns at fifteen percent remaining without rounding across the boundary', () => {
    expect(storageOf(paired({ detected: true, size: 100, free: 15 })).low).toBe(
      true,
    );
    expect(
      storageOf(paired({ detected: true, size: 100, free: 15.01 })).low,
    ).toBe(false);
    expect(storageOf(paired({ detected: true, size: 100, free: 0 })).low).toBe(
      true,
    );
    expect(storageOf(paired({ detected: true, free: 1 })).low).toBe(false);
    expect(storageOf(paired({ detected: false, size: 100, free: 1 })).low).toBe(
      false,
    );
  });
});

describe('camera SD capacity text', () => {
  const t = (key: string, values?: Record<string, unknown>): string =>
    `${String(values?.size)} ${key === 'buddy3d.megabytes' ? 'MB' : 'GB'}`;
  it('reads a nearly full card in MB and never as a full bar', () => {
    const storage = storageOf(
      paired({ detected: true, size: 29_000, free: 40 }),
    );
    expect(storage.percent).toBe(99);
    expect(capacity(40, t)).toBe('40 MB');
    expect(capacity(29_000, t)).toBe('28.3 GB');
  });
  it('reads OK and RW as a healthy card and anything else as not', () => {
    for (const status of ['OK', 'ok', 'RW', 'rw'])
      expect(cardStatusHealthy(status)).toBe(true);
    for (const status of ['RO', 'Error', 'ERROR', ''])
      expect(cardStatusHealthy(status)).toBe(false);
  });
});

// The camera reports RW for a healthy card, as it does OK; RO and the rest
// ask a person to check the card.
const card = (status: string, free = 80): PairedCamera =>
  paired({ detected: true, size: 100, free, used: 100 - free, status });

describe('a card the camera reports as RW', () => {
  it('reads as healthy in the overlay state, and RO does not', () => {
    expect(sdStateKey(card('RW'))).toBe('buddy3d.timelapseUnknownShort');
    expect(sdStateKey(card('RW', 10))).toBe('buddy3d.sdLow');
    expect(sdStateKey(card('RO'))).toBe('buddy3d.sdCheck');
  });
  it('lets a timelapse run, and RO does not', () => {
    expect(timelapseReadyOf(card('RW'))).toBe(true);
    expect(timelapseReadyOf(card('OK'))).toBe(true);
    expect(timelapseReadyOf(card('RO'))).toBe(false);
    expect(timelapseReadyOf(card('RW', 0))).toBe(false);
  });
  it('reads as ready or low on the Storage tab, and keeps an unknown word', () => {
    expect(storageReading(card('RW'))).toEqual({ key: 'buddy3d.sdReady' });
    expect(storageReading(card('ok'))).toEqual({ key: 'buddy3d.sdReady' });
    expect(storageReading(card('RW', 10))).toEqual({ key: 'buddy3d.sdLow' });
    expect(storageReading(card('RO'))).toEqual({ reported: 'RO' });
    expect(storageReading(paired({ detected: true }))).toEqual({
      key: 'buddy3d.storageUnknown',
    });
  });
});
