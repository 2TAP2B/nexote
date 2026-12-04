"use client";

import { useEffect, useRef, useState, type RefObject } from "react";

/** Pull distance (after damping) that opens on release. */
export const PULL_THRESHOLD = 64;
const MAX_PULL = 96;
// The finger travels twice the shown distance: a light, rubber-band feel.
const DAMPING = 0.5;

/**
 * Obsidian-style pull-down: dragging down while the scroll box is at its top
 * runs `onPull` on release past PULL_THRESHOLD. Returns the current (damped)
 * pull distance for an indicator; 0 when idle.
 *
 * Starts only at scrollTop 0 and only for a clearly vertical drag, so normal
 * scrolling, the pager's horizontal swipes and text selection are left alone.
 */
export function usePullDown(
  ref: RefObject<HTMLElement | null>,
  onPull: () => void,
  enabled: boolean,
): number {
  const [pull, setPull] = useState(0);
  const onPullRef = useRef(onPull);
  onPullRef.current = onPull;

  useEffect(() => {
    const el = ref.current;
    if (!el || !enabled) {
      setPull(0);
      return;
    }
    let start: { x: number; y: number } | null = null;
    let active = false;
    let distance = 0;

    const reset = () => {
      start = null;
      active = false;
      distance = 0;
      setPull(0);
    };
    const onStart = (e: TouchEvent) => {
      if (e.touches.length !== 1 || el.scrollTop > 0) {
        start = null;
        return;
      }
      start = { x: e.touches[0].clientX, y: e.touches[0].clientY };
      active = false;
    };
    const onMove = (e: TouchEvent) => {
      if (!start) return;
      const dx = e.touches[0].clientX - start.x;
      const dy = e.touches[0].clientY - start.y;
      if (!active) {
        // Decide once the finger has moved a little: down and mostly vertical.
        if (Math.abs(dx) < 8 && Math.abs(dy) < 8) return;
        if (dy <= 0 || Math.abs(dy) < Math.abs(dx) * 2 || el.scrollTop > 0) {
          start = null;
          return;
        }
        active = true;
      }
      // Keep the page still while pulling (the WebView would stretch it).
      if (e.cancelable) e.preventDefault();
      distance = Math.min(MAX_PULL, Math.max(0, dy * DAMPING));
      setPull(distance);
    };
    const onEnd = () => {
      const fire = active && distance >= PULL_THRESHOLD;
      reset();
      if (fire) onPullRef.current();
    };

    el.addEventListener("touchstart", onStart, { passive: true });
    // Not passive: an active pull cancels the native overscroll.
    el.addEventListener("touchmove", onMove, { passive: false });
    el.addEventListener("touchend", onEnd);
    el.addEventListener("touchcancel", reset);
    return () => {
      el.removeEventListener("touchstart", onStart);
      el.removeEventListener("touchmove", onMove);
      el.removeEventListener("touchend", onEnd);
      el.removeEventListener("touchcancel", reset);
    };
  }, [ref, enabled]);

  return pull;
}
