// Callout types (Obsidian's built-in kinds and their aliases): names, colors
// and icons. Kept apart from the editor plugin (callout.ts) so the toolbars
// can list the types without pulling Milkdown into the start-up bundle.

type Kind = { label: string; color: string; icon: string };

// fill:none inline: Crepe's menus set `fill` on icons (theirs are filled).
const svg = (paths: string) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" style="fill:none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${paths}</svg>`;

const ICONS: Record<string, string> = {
  pencil: '<path d="M21.17 6.81a1 1 0 0 0-3.99-3.99L3.84 16.17a2 2 0 0 0-.5.83l-1.32 4.35a.5.5 0 0 0 .62.62l4.35-1.32a2 2 0 0 0 .83-.5z"/><path d="m15 5 4 4"/>',
  info: '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/>',
  clipboard: '<rect width="8" height="4" x="8" y="2" rx="1"/><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><path d="M12 11h4"/><path d="M12 16h4"/><path d="M8 11h.01"/><path d="M8 16h.01"/>',
  todo: '<circle cx="12" cy="12" r="10"/><path d="m9 12 2 2 4-4"/>',
  flame: '<path d="M8.5 14.5A2.5 2.5 0 0 0 11 12c0-1.38-.5-2-1-3-1.07-2.14-.22-4.05 2-6 .5 2.5 2 4.9 4 6.5 2 1.6 3 3.5 3 5.5a7 7 0 1 1-14 0c0-1.15.43-2.29 1-3a2.5 2.5 0 0 0 2.5 2.5z"/>',
  check: '<path d="M20 6 9 17l-5-5"/>',
  help: '<circle cx="12" cy="12" r="10"/><path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3"/><path d="M12 17h.01"/>',
  warning: '<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4"/><path d="M12 17h.01"/>',
  x: '<path d="M18 6 6 18"/><path d="m6 6 12 12"/>',
  zap: '<path d="M4 14a1 1 0 0 1-.78-1.63l9.9-10.2a.5.5 0 0 1 .86.46l-1.92 6.02A1 1 0 0 0 13 10h7a1 1 0 0 1 .78 1.63l-9.9 10.2a.5.5 0 0 1-.86-.46l1.92-6.02A1 1 0 0 0 11 14z"/>',
  bug: '<path d="m8 2 1.88 1.88"/><path d="M14.12 3.88 16 2"/><path d="M9 7.13v-1a3 3 0 1 1 6 0v1"/><path d="M12 20c-3.3 0-6-2.7-6-6v-3a4 4 0 0 1 4-4h4a4 4 0 0 1 4 4v3c0 3.3-2.7 6-6 6"/><path d="M12 20v-9"/><path d="M6.53 9C4.6 8.8 3 7.1 3 5"/><path d="M6 13H2"/><path d="M3 21c0-2.1 1.7-3.9 3.8-4"/><path d="M20.97 5c0 2.1-1.6 3.8-3.5 4"/><path d="M22 13h-4"/><path d="M17.2 17c2.1.1 3.8 1.9 3.8 4"/>',
  list: '<path d="M3 12h.01"/><path d="M3 18h.01"/><path d="M3 6h.01"/><path d="M8 12h13"/><path d="M8 18h13"/><path d="M8 6h13"/>',
  quote: '<path d="M16 3a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2 1 1 0 0 1 1 1v1a2 2 0 0 1-2 2 1 1 0 0 0-1 1v2a1 1 0 0 0 1 1 6 6 0 0 0 6-6V5a2 2 0 0 0-2-2z"/><path d="M5 3a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2 1 1 0 0 1 1 1v1a2 2 0 0 1-2 2 1 1 0 0 0-1 1v2a1 1 0 0 0 1 1 6 6 0 0 0 6-6V5a2 2 0 0 0-2-2z"/>',
};

// Obsidian's built-in callout types (GitHub's five alerts map onto them).
const KINDS: Record<string, Kind> = {
  note: { label: "Note", color: "#448aff", icon: "pencil" },
  abstract: { label: "Abstract", color: "#00b0ff", icon: "clipboard" },
  info: { label: "Info", color: "#448aff", icon: "info" },
  todo: { label: "Todo", color: "#448aff", icon: "todo" },
  tip: { label: "Tip", color: "#00bfa5", icon: "flame" },
  success: { label: "Success", color: "#00c853", icon: "check" },
  question: { label: "Question", color: "#ffab00", icon: "help" },
  warning: { label: "Warning", color: "#ff9100", icon: "warning" },
  failure: { label: "Failure", color: "#ff5252", icon: "x" },
  danger: { label: "Danger", color: "#ff1744", icon: "zap" },
  bug: { label: "Bug", color: "#f50057", icon: "bug" },
  example: { label: "Example", color: "#7c4dff", icon: "list" },
  quote: { label: "Quote", color: "#9e9e9e", icon: "quote" },
};

const ALIASES: Record<string, string> = {
  summary: "abstract",
  tldr: "abstract",
  hint: "tip",
  important: "tip",
  check: "success",
  done: "success",
  help: "question",
  faq: "question",
  caution: "warning",
  attention: "warning",
  fail: "failure",
  missing: "failure",
  error: "danger",
  cite: "quote",
};

/** Style of a callout type; unknown types look like notes, labelled with their name. */
export function calloutKind(type: string): Kind & { key: string } {
  const lower = type.toLowerCase();
  const key = KINDS[lower] ? lower : ALIASES[lower];
  if (key) return { key, ...KINDS[key], label: KINDS[lower]?.label ?? lower.charAt(0).toUpperCase() + lower.slice(1) };
  return { key: "note", ...KINDS.note, label: type ? type.charAt(0).toUpperCase() + type.slice(1) : "Note" };
}

/** Every built-in type, in Obsidian's order (the toolbar's callout menu, the type picker). */
export const CALLOUT_TYPES = [
  "note",
  "abstract",
  "info",
  "todo",
  "tip",
  "success",
  "question",
  "warning",
  "failure",
  "danger",
  "bug",
  "example",
  "quote",
] as const;
export type CalloutType = (typeof CALLOUT_TYPES)[number];

/** The common types offered in the "/" menus. */
export const CALLOUT_INSERT_TYPES = ["info", "tip", "warning", "danger", "note"] as const satisfies readonly CalloutType[];

/** Display name of a callout type ("Info"). */
export const calloutLabel = (type: string) => calloutKind(type).label;

/** The type's icon as an SVG string (Crepe menus take HTML strings). */
export const calloutIconSvg = (type: string) => svg(ICONS[calloutKind(type).icon]);
