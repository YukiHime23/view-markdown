import "@testing-library/jest-dom";
import { afterAll } from "vitest";

if (typeof Range !== "undefined") {
  if (!Range.prototype.getClientRects) {
    Range.prototype.getClientRects = () => ({
      length: 0,
      item: () => null,
      [Symbol.iterator]: function* () {}
    }) as unknown as DOMRectList;
  }
  if (!Range.prototype.getBoundingClientRect) {
    Range.prototype.getBoundingClientRect = () =>
      ({
        x: 0,
        y: 0,
        width: 0,
        height: 0,
        top: 0,
        right: 0,
        bottom: 0,
        left: 0,
        toJSON: () => ({})
      }) as DOMRect;
  }
}

// Track intervals created during test module evaluation / execution (e.g. @wailsio/runtime/dist/drag.js
// 50ms dragEnvPoll) and clear any uncleaned handles before jsdom tears down global `window`.
const trackedIntervals = new Set<ReturnType<typeof setInterval>>();
const nativeSetInterval = globalThis.setInterval;
const nativeClearInterval = globalThis.clearInterval;

const wrappedSetInterval: typeof setInterval = ((
  handler: TimerHandler,
  timeout?: number,
  ...args: unknown[]
) => {
  const id = Reflect.apply(nativeSetInterval, globalThis, [
    handler,
    timeout,
    ...args
  ]) as ReturnType<typeof setInterval>;
  trackedIntervals.add(id);
  return id;
}) as typeof setInterval;

const wrappedClearInterval: typeof clearInterval = ((
  id?: ReturnType<typeof setInterval>
) => {
  if (id !== undefined) {
    trackedIntervals.delete(id);
  }
  return Reflect.apply(nativeClearInterval, globalThis, [id]);
}) as typeof clearInterval;

globalThis.setInterval = wrappedSetInterval;
globalThis.clearInterval = wrappedClearInterval;

if (typeof window !== "undefined") {
  if (window.setInterval !== wrappedSetInterval) {
    window.setInterval = wrappedSetInterval;
  }
  if (window.clearInterval !== wrappedClearInterval) {
    window.clearInterval = wrappedClearInterval;
  }
}

afterAll(() => {
  for (const id of trackedIntervals) {
    Reflect.apply(nativeClearInterval, globalThis, [id]);
  }
  trackedIntervals.clear();
});
