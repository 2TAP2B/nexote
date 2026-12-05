"use client";

import { Ban, Search } from "lucide-react";
import { useMemo, useState } from "react";

import { FOLDER_LABEL_COLORS, FOLDER_LABEL_HEX } from "@/lib/api";
import { ICON_GROUPS, getIcon, iconSearchText } from "@/lib/icons";

// Phones and tablets: no autofocus (it would pop the keyboard over the grid).
const finePointer =
  typeof window !== "undefined" && typeof window.matchMedia === "function" && window.matchMedia("(pointer: fine)").matches;

/** Where a picker popover of `width` goes for an anchor spanning
 *  `top`…`bottom` at `left`: below it when there's room for a useful part
 *  of the grid, else above; always inside the viewport, scrolling within. */
export function placePopover(left: number, top: number, bottom: number, width: number) {
  const vw = window.innerWidth;
  const vh = window.innerHeight;
  const x = Math.max(8, Math.min(left, vw - width - 8));
  const below = vh - bottom - 12;
  const above = top - 12;
  if (below >= 320 || below >= above) return { left: x, top: bottom + 4, maxHeight: Math.min(below, vh * 0.7) };
  const maxHeight = Math.min(above, vh * 0.7);
  return { left: x, top: top - 4 - maxHeight, maxHeight };
}

/**
 * The icon chooser shared by every picker (vaults, notes, folders, settings):
 * a search field, an optional row of label colors, then the icons in groups
 * (one flat list while searching). Icons preview in the chosen color.
 */
export function IconGrid({
  value,
  onIcon,
  color,
  onColor,
  clearLabel,
  cell = 36,
  cols = 8,
}: {
  /** The current icon name ("" or undefined = none). */
  value?: string;
  /** A picked icon, or null for `clearLabel`. */
  onIcon: (name: string | null) => void;
  /** The current label color; with `onColor`, the color row shows. */
  color?: string;
  onColor?: (color: string) => void;
  /** Text of a "no icon" button; omitted = no such button. */
  clearLabel?: string;
  cell?: number;
  cols?: number;
}) {
  const [query, setQuery] = useState("");
  const tint = color ? FOLDER_LABEL_HEX[color] : undefined;

  const groups = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return ICON_GROUPS;
    const hits = ICON_GROUPS.flatMap((g) => g.names.filter((n) => iconSearchText(n, g.label).includes(q)));
    return [{ label: "", names: [...new Set(hits)] }];
  }, [query]);

  const width = cols * cell + (cols - 1) * 4;

  return (
    <div style={{ width, maxWidth: "100%" }}>
      <label className="mb-2 flex items-center gap-2 rounded-md border border-border bg-muted/40 px-2" style={{ height: 32 }}>
        <Search className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
        <input
          autoFocus={finePointer}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Search icons"
          aria-label="Search icons"
          className="min-w-0 flex-1 bg-transparent text-[13px] outline-none placeholder:text-muted-foreground"
        />
      </label>

      {onColor && (
        <div className="mb-2 flex items-center gap-1.5" role="radiogroup" aria-label="Color">
          <button
            type="button"
            role="radio"
            aria-checked={!color}
            title="No color"
            aria-label="No color"
            onClick={() => onColor("")}
            className={
              "flex h-7 w-7 items-center justify-center rounded-full border border-border text-muted-foreground transition-colors hover:bg-muted" +
              (!color ? " ring-2 ring-primary ring-offset-1 ring-offset-background" : "")
            }
          >
            <Ban className="h-3.5 w-3.5" />
          </button>
          {FOLDER_LABEL_COLORS.map((c) => (
            <button
              key={c}
              type="button"
              role="radio"
              aria-checked={color === c}
              title={c.charAt(0).toUpperCase() + c.slice(1)}
              aria-label={c}
              onClick={() => onColor(c)}
              className={
                "h-7 w-7 rounded-full transition-transform hover:scale-110" +
                (color === c ? " ring-2 ring-primary ring-offset-1 ring-offset-background" : "")
              }
              style={{ background: FOLDER_LABEL_HEX[c] }}
            />
          ))}
        </div>
      )}

      {groups.map((g) => (
        <div key={g.label || "results"} className="mb-1.5">
          {g.label && (
            <div className="px-0.5 pb-1 pt-1 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">{g.label}</div>
          )}
          <div className="grid" style={{ gridTemplateColumns: `repeat(${cols}, ${cell}px)`, gap: 4 }}>
            {g.names.map((name) => {
              const Icon = getIcon(name, Ban);
              const selected = name === value;
              return (
                <button
                  key={name}
                  type="button"
                  title={name}
                  aria-label={name}
                  aria-pressed={selected}
                  onClick={() => onIcon(name)}
                  className={
                    "flex items-center justify-center rounded-md transition-colors hover:bg-muted" +
                    (selected ? " bg-primary/15" : "")
                  }
                  style={{ width: cell, height: cell, color: tint ?? (selected ? "var(--primary)" : "var(--foreground)") }}
                >
                  <Icon size={18} />
                </button>
              );
            })}
          </div>
        </div>
      ))}
      {groups[0]?.names.length === 0 && (
        <p className="px-1 py-3 text-center text-[13px] text-muted-foreground">No icon matches “{query.trim()}”.</p>
      )}

      {clearLabel && (
        <button
          type="button"
          onClick={() => onIcon(null)}
          className="mt-1 w-full rounded-md px-2 py-1.5 text-[13px] text-muted-foreground transition-colors hover:bg-muted"
        >
          {clearLabel}
        </button>
      )}
    </div>
  );
}
