"use client";

import { Database } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

import { useAndroidBack } from "@/lib/android-back";
import { IconGrid, placePopover } from "@/components/IconGrid";
import { getIcon, type IconComponent } from "@/lib/icons";
import { cx, useIsMobileSettings } from "./ui";

const COLS = 8;
const GAP = 4;
const PAD = 8;

/**
 * Icon button that opens a grid of icons (vault icons). The grid is portaled
 * to <body> so the settings cards' overflow clipping can't cut it off; the
 * settings shells skip their Escape-to-close while it is open
 * (`data-settings-popover`).
 */
export function IconPicker({
  value,
  onChange,
  label,
  fallback = Database,
}: {
  value: string;
  onChange: (icon: string) => void;
  label: string;
  /** Shown on the button while no icon is set. */
  fallback?: IconComponent;
}) {
  const mobile = useIsMobileSettings();
  const cell = mobile ? 40 : 36;
  const [pos, setPos] = useState<{ left: number; top: number; maxHeight: number } | null>(null);
  const btnRef = useRef<HTMLButtonElement>(null);
  const popRef = useRef<HTMLDivElement>(null);
  const Current = getIcon(value, fallback);
  const open = pos !== null;
  useAndroidBack(() => setPos(null), open);

  const toggle = () => {
    if (open || !btnRef.current) {
      setPos(null);
      return;
    }
    const r = btnRef.current.getBoundingClientRect();
    const width = COLS * cell + (COLS - 1) * GAP + 2 * PAD;
    setPos(placePopover(r.left, r.top, r.bottom, width));
  };

  useEffect(() => {
    if (!open) return;
    const close = () => setPos(null);
    const onPointerDown = (e: PointerEvent) => {
      const t = e.target as Node;
      if (popRef.current?.contains(t) || btnRef.current?.contains(t)) return;
      close();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") close();
    };
    // The grid is positioned once; scrolling the page would detach it.
    const onScroll = (e: Event) => {
      if (!popRef.current?.contains(e.target as Node)) close();
    };
    document.addEventListener("pointerdown", onPointerDown, true);
    document.addEventListener("keydown", onKey);
    window.addEventListener("scroll", onScroll, true);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown, true);
      document.removeEventListener("keydown", onKey);
      window.removeEventListener("scroll", onScroll, true);
    };
  }, [open]);

  return (
    <>
      <button
        ref={btnRef}
        type="button"
        aria-label={label}
        title={label}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={toggle}
        className={cx(
          "flex shrink-0 items-center justify-center border border-border bg-background text-muted-foreground transition-colors hover:bg-muted hover:text-foreground",
          mobile ? "h-10 w-10 rounded-lg" : "h-8 w-8 rounded-md",
        )}
      >
        <Current size={mobile ? 18 : 16} />
      </button>
      {pos &&
        createPortal(
          <div
            ref={popRef}
            role="dialog"
            aria-label={label}
            data-settings-popover=""
            className="fixed z-[80] overflow-y-auto rounded-lg border border-border bg-background shadow-xl"
            style={{ left: pos.left, top: pos.top, maxHeight: pos.maxHeight, padding: PAD }}
          >
            <IconGrid
              value={value}
              cell={cell}
              cols={COLS}
              onIcon={(name) => {
                if (name) onChange(name);
                setPos(null);
              }}
            />
          </div>,
          document.body,
        )}
    </>
  );
}
