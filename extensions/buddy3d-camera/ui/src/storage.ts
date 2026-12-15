import type { ModuleHost } from '@prusa/connect-ui/slots';

import type { PairedCamera } from './api';

/**
 * Whether the status string the camera reports for its SD card means the card
 * works. The firmware sends OK or RW for a healthy card; RO, Error and the
 * rest mean a person should check it.
 */
export const cardStatusHealthy = (status: string): boolean =>
  ['OK', 'RW'].includes(status.toUpperCase());

/** Capacity reported by the camera, without filling missing readings with zero. */
export const storageOf = (paired: PairedCamera) => {
  const card = paired.status?.sd_card;
  const valid = (value: number | undefined): value is number =>
    card?.detected === true &&
    value !== undefined &&
    Number.isFinite(value) &&
    value >= 0;
  const total = valid(card?.size) && card.size > 0 ? card.size : undefined;
  const bounded = (value: number | undefined): value is number =>
    valid(value) && (total === undefined || value <= total);
  let free = bounded(card?.free) ? card.free : undefined;
  let used = bounded(card?.used) ? card.used : undefined;
  // Firmware rounds readings to MB. Contradictory readings remain unknown.
  if (
    total !== undefined &&
    free !== undefined &&
    used !== undefined &&
    Math.abs(free + used - total) > 1
  ) {
    free = undefined;
    used = undefined;
  } else if (total !== undefined) {
    free ??= used === undefined ? undefined : total - used;
    used ??= free === undefined ? undefined : total - free;
  }
  const percent =
    total !== undefined && used !== undefined
      ? Math.floor((used / total) * 100)
      : undefined;
  const low = total !== undefined && free !== undefined && free / total <= 0.15;
  return { card, total, free, used, percent, low };
};

/**
 * A size the camera reports in MB, as a person reads it: whole MB under 1 GB,
 * GB to one decimal from there. A card with 40 MB left must not read as 0 GB.
 */
export const capacity = (mb: number, t: ModuleHost['t']): string =>
  mb < 1024
    ? t('buddy3d.megabytes', {
        size: new Intl.NumberFormat(undefined, {
          maximumFractionDigits: 0,
        }).format(mb),
      })
    : t('buddy3d.gigabytes', {
        size: new Intl.NumberFormat(undefined, {
          maximumFractionDigits: 1,
        }).format(mb / 1024),
      });

/**
 * The key of the short state the overlay shows beside the SD card: what is
 * wrong with the card first, then the timelapse.
 */
export const sdStateKey = (paired: PairedCamera | undefined): string => {
  if (!paired?.connected) return 'buddy3d.offline';
  const storage = storageOf(paired);
  if (storage.card === undefined) return 'buddy3d.sdUnavailable';
  if (!storage.card.detected) return 'buddy3d.sdMissing';
  if (storage.free === 0) return 'buddy3d.sdFull';
  const reported = storage.card.status;
  if (reported && !cardStatusHealthy(reported)) return 'buddy3d.sdCheck';
  if (storage.low) return 'buddy3d.sdLow';
  if (paired.status?.timelapse === undefined)
    return 'buddy3d.timelapseUnknownShort';
  return paired.status.timelapse
    ? 'buddy3d.timelapseOnShort'
    : 'buddy3d.timelapseOffShort';
};

/** Whether the card can take a timelapse: present, healthy and not full. */
export const timelapseReadyOf = (paired: PairedCamera | undefined): boolean => {
  if (paired?.connected !== true) return false;
  const { card, free } = storageOf(paired);
  return (
    card?.detected === true &&
    card.status !== undefined &&
    cardStatusHealthy(card.status) &&
    free !== 0
  );
};

/**
 * What the Storage tab reads for the card: a key, or the word the camera
 * reported when it is a status the module does not know.
 */
export type StorageReading = { key: string } | { reported: string };

export const storageReading = (paired: PairedCamera): StorageReading => {
  if (!paired.connected) return { key: 'buddy3d.storageLastKnown' };
  const { card, low } = storageOf(paired);
  if (card === undefined) return { key: 'buddy3d.storageUnknown' };
  if (!card.detected) return { key: 'buddy3d.sdMissing' };
  if (card.status === undefined) return { key: 'buddy3d.storageUnknown' };
  if (!cardStatusHealthy(card.status)) return { reported: card.status };
  return { key: low ? 'buddy3d.sdLow' : 'buddy3d.sdReady' };
};
