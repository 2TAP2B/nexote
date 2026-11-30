"use client";

import { useCallback, useSyncExternalStore } from "react";

// Per-device view switches for threads, persisted in localStorage (like the
// tree sort) and shared by every component that reads them: the thread menus
// offer them next to the marks.

type Flag = {
  getSnapshot: () => boolean;
  subscribe: (listener: () => void) => () => void;
  toggle: () => void;
};

function persistedFlag(key: string): Flag {
  const listeners = new Set<() => void>();
  // getSnapshot runs on every render and must return a stable value between
  // localStorage changes, so the parsed result is cached by the raw string.
  let lastRaw: string | null = null;
  let lastValue = false;
  // localStorage that throws on write (private mode, quota): the toggled
  // value lives here until the tab closes.
  let broken = false;
  let sessionValue = false;

  const getSnapshot = (): boolean => {
    if (broken) return sessionValue;
    let raw: string | null = null;
    try {
      raw = localStorage.getItem(key);
    } catch {
      raw = null;
    }
    if (raw !== lastRaw) {
      lastRaw = raw;
      lastValue = raw === "1";
    }
    return lastValue;
  };

  // The storage event only fires in the OTHER tabs, so same-tab toggles go
  // through the listener set and cross-tab ones through the event.
  const subscribe = (listener: () => void) => {
    window.addEventListener("storage", listener);
    listeners.add(listener);
    return () => {
      window.removeEventListener("storage", listener);
      listeners.delete(listener);
    };
  };

  const toggle = () => {
    const next = !getSnapshot();
    try {
      localStorage.setItem(key, next ? "1" : "0");
    } catch {
      broken = true;
      sessionValue = next;
    }
    for (const l of listeners) l();
  };

  return { getSnapshot, subscribe, toggle };
}

// Server snapshot: the static export and SSR passes never read localStorage.
const getServerSnapshot = () => false;

function useFlag(flag: Flag): [boolean, () => void] {
  const value = useSyncExternalStore(flag.subscribe, flag.getSnapshot, getServerSnapshot);
  const toggle = useCallback(() => flag.toggle(), [flag]);
  return [value, toggle];
}

// Whether solved threads leave the stream and the Threads view, and done
// posts leave the open thread.
const hideDone = persistedFlag("nexote:threads-hide-done");
// Whether an open thread orders its posts by mark instead of time.
const sortByPriority = persistedFlag("nexote:threads-sort-priority");

/** [hideDoneTopics, toggle] — shared by every thread menu, the stream and the list. */
export function useHideDoneTopics(): [boolean, () => void] {
  return useFlag(hideDone);
}

/** [sortByPriority, toggle] — the open thread's post order. */
export function useSortByPriority(): [boolean, () => void] {
  return useFlag(sortByPriority);
}
