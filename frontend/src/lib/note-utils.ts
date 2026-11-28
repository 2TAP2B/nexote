"use client";

// The note title is an H2 (##) heading at the start of the body.
// (H1 was avoided because a custom Ctrl+A handler that excluded the H1 title
// caused the editor to scroll-jump; with H2 the native Ctrl+A runs, which
// doesn't jump.) These helpers also migrate legacy H1 titles to H2 on save.
export function extractTitleHeading(body: string): string | null {
  const m = body.match(/^##? (.+)$/m);
  return m ? m[1].trim() : null;
}

export function replaceOrAddTitleHeading(body: string, title: string): string {
  const heading = `## ${title}`;
  if (/^##? .+$/m.test(body)) {
    return body.replace(/^##? .+$/m, heading);
  }
  return body ? `${heading}\n\n${body}` : heading;
}

// Replaces tokens in a title template with the current date/time.
// Supported tokens:
//   DAY   → full weekday name (Monday)
//   DDD   → abbreviated weekday (Mon)
//   DD    → day of month, zero-padded (12)
//   MM    → month number, zero-padded (08)
//   MMM   → abbreviated month name (Aug)
//   YY    → 2-digit year (25)
//   YYYY  → 4-digit year (2025)
//   HH    → hours, zero-padded 24h (14)
//   mm    → minutes, zero-padded (30)
//   ss    → seconds, zero-padded (05)
// Any literal text not matching a token is kept as-is.
export function formatTitle(template: string, date = new Date()): string {
  const days = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
  const daysShort = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
  const months = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
  const monthsShort = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

  const pad = (n: number) => String(n).padStart(2, "0");

  // Replace longest tokens first so "YYYY" doesn't partially match "YY".
  return template
    .replace(/DAY/g, days[date.getDay()])
    .replace(/DDD/g, daysShort[date.getDay()])
    .replace(/YYYY/g, String(date.getFullYear()))
    .replace(/MMM/g, monthsShort[date.getMonth()])
    .replace(/YY/g, pad(date.getFullYear() % 100))
    .replace(/DD/g, pad(date.getDate()))
    .replace(/MM/g, pad(date.getMonth() + 1))
    .replace(/HH/g, pad(date.getHours()))
    .replace(/mm/g, pad(date.getMinutes()))
    .replace(/ss/g, pad(date.getSeconds()));
}

const DATE_TITLE = /^\d{4}-\d{2}-\d{2}$/;

// How a note's title is shown: a journal note's date title uses the
// configured daily-notes format (Settings › Editor › Daily notes); the
// stored title stays YYYY-MM-DD, so the day matching never changes. Other
// notes show their title as it is.
export function shownNoteTitle(title: string, journal: boolean, dateFormat: string): string {
  if (!journal || !dateFormat.trim() || !DATE_TITLE.test(title)) return title;
  return formatTitle(dateFormat.trim(), new Date(`${title}T00:00`));
}

// Local-time YYYY-MM-DD — the journal's day key (toISOString would shift
// days across UTC midnight).
export function localDateKey(d: Date = new Date()): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

// Plain-text preview of a markdown body for note lists. Mirrors makeSnippet
// in backend/notes/snippet.go — keep both in sync.
const ESC_BASE = 0xe000;
const RE_ESCAPE = /\\([\\`*_{}[\]()#+\-.!|>~$=<&:])/g;
const RE_FENCE = /^(```|~~~)/;
const RE_HR = /^([-*_])(\s*[-*_]){2,}$/;
const RE_TABLE_SEP = /^\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)+\|?$/;
const RE_REF_DEF = /^\[[^\]]+\]:\s/;
const RE_HEADING = /^#{1,6}(\s+|$)/;
const RE_LIST_MARKER = /^(?:[-+*]|\d+[.)])(?:\s+|$)/;
const RE_TASK_BOX = /^\[[ xX/-]\](?:\s+|$)/;
const NAMED_ENTITIES: Record<string, string> = {
  amp: "&", lt: "<", gt: ">", quot: '"', apos: "'", nbsp: " ",
};

function decodeEntities(s: string): string {
  return s.replace(/&(#x[0-9a-f]+|#\d+|[a-z]+);/gi, (m, e: string) => {
    if (e[0] === "#") {
      const code = e[1] === "x" || e[1] === "X" ? parseInt(e.slice(2), 16) : parseInt(e.slice(1), 10);
      return Number.isFinite(code) && code > 0 && code <= 0x10ffff ? String.fromCodePoint(code) : m;
    }
    return NAMED_ENTITIES[e.toLowerCase()] ?? m;
  });
}

function cleanLine(line: string): string {
  let t = line.replace(RE_ESCAPE, (_, c: string) => String.fromCharCode(ESC_BASE + c.charCodeAt(0)));
  t = t.replace(/^(>\s?)+/, "").replace(/^\[![^\]]+\][+-]?\s*/, "").replace(RE_HEADING, "");
  for (;;) {
    const n = t.replace(RE_LIST_MARKER, "").replace(RE_TASK_BOX, "");
    if (n === t) break;
    t = n;
  }
  if (t.startsWith("|")) t = t.replace(/^[|\s]+|[|\s]+$/g, "").replace(/\|/g, " ");
  t = t
    .replace(/<!--.*?-->/g, " ")
    .replace(/<((?:https?|mailto|ftp):[^>\s]+)>/g, "$1")
    .replace(/<\/?[A-Za-z][^>]*>/g, " ")
    .replace(/!\[\[[^\]]*\]\]/g, "")
    .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
    .replace(/\[\[([^\]|]+)(?:\|([^\]]+))?\]\]/g, (_, a: string, b?: string) => b || a)
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/\[([^\]]+)\]\[[^\]]*\]/g, "$1")
    .replace(/\[\^[^\]]+\]/g, "")
    .replace(/\*+|~~|==|`+/g, "")
    .replace(/(^|[^\p{L}\p{N}])_+/gu, "$1")
    .replace(/_+([^\p{L}\p{N}]|$)/gu, "$1");
  t = decodeEntities(t).replace(/[\ue000-\ue07f]/g, (c) => String.fromCharCode(c.charCodeAt(0) - ESC_BASE));
  return t.replace(/[\u200b\ufeff]/g, "").replace(/\s+/g, " ").trim();
}

export function makeSnippet(body: string | undefined, limit = 150): string {
  if (!body) return "";
  const parts: string[] = [];
  let length = 0;
  let titleChecked = false;
  let inFence = false;
  let inMath = false;
  for (const raw of body.split("\n")) {
    // Editors leave zero-width spaces on "empty" paragraphs.
    const line = raw.replace(/^[\s\u200b\ufeff]+|[\s\u200b\ufeff]+$/g, "");
    if (!line) continue;
    if (!titleChecked) {
      titleChecked = true;
      if (RE_HEADING.test(line)) continue;
    }
    if (RE_FENCE.test(line)) {
      inFence = !inFence;
      continue;
    }
    if (line === "$$" || (line.startsWith("$$") && !(line.length > 4 && line.endsWith("$$")))) {
      inMath = !inMath;
      continue;
    }
    if (inFence || inMath || RE_HR.test(line) || RE_TABLE_SEP.test(line) || RE_REF_DEF.test(line)) continue;
    const t = cleanLine(line);
    if (!t) continue;
    parts.push(t);
    length += t.length + 1;
    if (length > limit) break;
  }
  const chars = Array.from(parts.join(" "));
  return chars.length > limit ? chars.slice(0, limit).join("").trimEnd() + "…" : chars.join("");
}
