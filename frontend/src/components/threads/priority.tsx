"use client";

// Priorities for threads and their posts: 1 is the most urgent. Each has a
// name and a color (a list reads at a glance, and without color vision the
// names say it).

export type PriorityLevel = 1 | 2 | 3 | 4 | 5;

export const PRIORITIES: Record<PriorityLevel, { label: string; color: string }> = {
  1: { label: "Critical", color: "#ef4444" },
  2: { label: "High", color: "#f97316" },
  3: { label: "Medium", color: "#eab308" },
  4: { label: "Low", color: "#3b82f6" },
  5: { label: "Someday", color: "#94a3b8" },
};

export const PRIORITY_LEVELS: PriorityLevel[] = [1, 2, 3, 4, 5];

export function isPriorityLevel(p: number): p is PriorityLevel {
  return p >= 1 && p <= 5 && Number.isInteger(p);
}

/** A small dot in the priority's color — the marker for menus and filters. */
export function PriorityDot({ priority, size = 10 }: { priority: number; size?: number }) {
  if (!isPriorityLevel(priority)) return null;
  return (
    <span
      className="inline-block shrink-0 rounded-full"
      style={{ width: size, height: size, background: PRIORITIES[priority].color }}
      aria-hidden
    />
  );
}

/** The priority's name in its color ("High"); nothing for no priority. The
 * text is mixed toward the theme's text color: yellow or gray raw would sit
 * too low-contrast on the light tint in light mode. The dot and the card
 * edge keep the raw color. */
export function PriorityBadge({ priority }: { priority: number }) {
  if (!isPriorityLevel(priority)) return null;
  const { color, label } = PRIORITIES[priority];
  return (
    <span
      className="inline-flex shrink-0 items-center gap-1 rounded-full px-1.5 py-px text-[10px] font-semibold uppercase tracking-wide"
      style={{
        color: `color-mix(in srgb, ${color} 72%, var(--foreground))`,
        background: `color-mix(in srgb, ${color} 14%, transparent)`,
      }}
      title={`${label} priority`}
    >
      {label}
    </span>
  );
}
