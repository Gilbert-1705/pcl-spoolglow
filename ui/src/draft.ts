import type { Strip } from './api';

/** A strip as typed: the numbers stay text until saved. */
export interface Draft {
  controller: string;
  leds: string;
  first: string;
  gap: string;
  reverse: boolean;
}

/** A whole number typed as text, NaN for anything else. */
export const whole = (text: string): number =>
  /^\d+$/.test(text.trim()) ? Number(text) : Number.NaN;

/** The draft of a saved strip, or a new one on the first controller. */
export const draftOf = (strip: Strip | undefined, controllers: number[]): Draft =>
  strip
    ? {
        controller: String(strip.controller),
        leds: String(strip.leds),
        first: String(strip.first),
        gap: String(strip.gap),
        reverse: strip.reverse,
      }
    : {
        controller: String(controllers[0] ?? 1),
        leds: '60',
        first: '0',
        gap: '0',
        reverse: false,
      };

export const stripOf = (deviceId: string, d: Draft): Strip => ({
  device_id: deviceId,
  controller: Number(d.controller),
  leds: whole(d.leds),
  first: whole(d.first),
  gap: whole(d.gap),
  reverse: d.reverse,
});

/** Whether the draft is the saved strip, so a test lights what is shown. */
export const sameAs = (saved: Strip | undefined, deviceId: string, d: Draft): boolean => {
  if (!saved) return false;
  const now = stripOf(deviceId, d);

  return (
    saved.controller === now.controller &&
    saved.leds === now.leds &&
    saved.first === now.first &&
    saved.gap === now.gap &&
    saved.reverse === now.reverse
  );
};
