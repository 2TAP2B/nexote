"use client";

import { useCallback, useEffect, useState } from "react";

// Whether solved (done) threads are hidden from the stream and the Threads
// view. A view preference, persisted per device (like the tree sort): the
// thread menus offer it next to the marks, so marking a topic done and
// hiding it is one flow.
const KEY = "nexote:threads-hide-done";

let value: boolean | null = null;
const listeners = new Set<() => void>();

function read(): boolean {
  if (value === null) {
    try {
      value = localStorage.getItem(KEY) === "1";
    } catch {
      value = false;
    }
  }
  return value;
}

function write(next: boolean) {
  value = next;
  try {
    localStorage.setItem(KEY, next ? "1" : "0");
  } catch {
    // Private mode etc.: the toggle works for the session.
  }
  for (const l of listeners) l();
}

/** [hideDoneTopics, toggle] — shared by every thread menu, the stream and the list. */
export function useHideDoneTopics(): [boolean, () => void] {
  const [hide, setHide] = useState(read);
  useEffect(() => {
    const listener = () => setHide(read());
    listeners.add(listener);
    return () => {
      listeners.delete(listener);
    };
  }, []);
  const toggle = useCallback(() => write(!read()), []);
  return [hide, toggle];
}
