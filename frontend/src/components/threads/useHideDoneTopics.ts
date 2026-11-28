"use client";

import { useCallback, useSyncExternalStore } from "react";

// Whether solved (done) threads are hidden from the stream and the Threads
// view. A view preference, persisted per device (like the tree sort): the
// thread menus offer it next to the marks, so marking a topic done and
// hiding it is one flow.
const KEY = "nexote:threads-hide-done";

const listeners = new Set<() => void>();
// getSnapshot runs on every render and must return a stable value between
// localStorage changes, so the parsed result is cached by the raw string.
let lastRaw: string | null = null;
let lastValue = false;
// localStorage that throws on write (private mode, quota): the toggled value
// lives here until the tab closes.
let broken = false;
let sessionValue = false;

function readRaw(): string | null {
  try {
    return localStorage.getItem(KEY);
  } catch {
    return null;
  }
}

function getSnapshot(): boolean {
  if (broken) return sessionValue;
  const raw = readRaw();
  if (raw !== lastRaw) {
    lastRaw = raw;
    lastValue = raw === "1";
  }
  return lastValue;
}

// The storage event only fires in the OTHER tabs, so same-tab toggles go
// through the listener set and cross-tab ones through the event.
function subscribe(listener: () => void): () => void {
  window.addEventListener("storage", listener);
  listeners.add(listener);
  return () => {
    window.removeEventListener("storage", listener);
    listeners.delete(listener);
  };
}

// Server snapshot: the static export and SSR passes never read localStorage.
const getServerSnapshot = () => false;

/** [hideDoneTopics, toggle] — shared by every thread menu, the stream and the list. */
export function useHideDoneTopics(): [boolean, () => void] {
  const hide = useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);
  const toggle = useCallback(() => {
    const next = !getSnapshot();
    try {
      localStorage.setItem(KEY, next ? "1" : "0");
    } catch {
      broken = true;
      sessionValue = next;
    }
    for (const l of listeners) l();
  }, []);
  return [hide, toggle];
}
