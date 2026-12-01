"use client";

import { Info, X } from "lucide-react";
import { useEffect, useState } from "react";

// Messages the user must see even though nothing on screen shows them, e.g.
// "your version was saved as a copy" after two people edited the same lines.
// Anything can show one with showNotice(); it stays until dismissed.

const NOTICE_EVENT = "nexote:notice";

export function showNotice(text: string) {
  window.dispatchEvent(new CustomEvent(NOTICE_EVENT, { detail: text }));
}

export default function NoticeToast() {
  const [notices, setNotices] = useState<string[]>([]);
  useEffect(() => {
    const onNotice = (e: Event) => {
      const text = e instanceof CustomEvent && typeof e.detail === "string" ? e.detail : "";
      if (text) setNotices((prev) => [...prev.filter((n) => n !== text), text].slice(-3));
    };
    window.addEventListener(NOTICE_EVENT, onNotice);
    return () => window.removeEventListener(NOTICE_EVENT, onNotice);
  }, []);
  if (notices.length === 0) return null;
  return (
    <div
      className="pointer-events-none fixed left-1/2 z-[70] flex -translate-x-1/2 flex-col items-center gap-2"
      style={{ top: "calc(env(safe-area-inset-top) + 12px)" }}
    >
      {notices.map((text) => (
        <div
          key={text}
          role="status"
          className="pointer-events-auto flex max-w-[min(30rem,calc(100vw-2rem))] items-start gap-2 rounded-xl px-3 py-2 text-sm shadow-lg"
          style={{ background: "var(--background)", border: "1px solid var(--border)", color: "var(--foreground)" }}
        >
          <Info className="mt-0.5 h-4 w-4 shrink-0 text-amber-500" />
          <span className="min-w-0 flex-1">{text}</span>
          <button
            type="button"
            aria-label="Dismiss"
            className="shrink-0 opacity-60 hover:opacity-100"
            onClick={() => setNotices((prev) => prev.filter((n) => n !== text))}
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      ))}
    </div>
  );
}
