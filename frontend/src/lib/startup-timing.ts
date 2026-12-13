// Start-up timings of the Android app. The page sends its own part with
// "ready" (from the browser's performance entries: the HTML, the script and
// style downloads, first paint, every API request); the app adds its native
// steps (process, Go engine, WebView) and sends the whole timeline back as
// {"type":"startup"} (and with every later "info"), shown in Settings › About.

/** One step of a start, in ms; start === end marks a moment. */
export type StartSpan = { label: string; start: number; end: number };

/** A whole start as the app reports it: ms from the process start (cold) or
 *  the activity's creation (warm) to "ready". */
export type StartReport = { cold: boolean; at: number; total: number; spans: StartSpan[] };

const now = () => (typeof performance === "undefined" ? 0 : performance.now());

// When this module ran: the app's code has been downloaded and parsed.
const appCodeAt = now();
let mountedAt = -1;

/** The app's shell mounted (React rendered and ran its first effects). */
export function markAppMounted(): void {
  if (mountedAt < 0) mountedAt = now();
}

const round = (ms: number) => Math.round(ms);

/** What the page did since its navigation started, relative to
 *  performance.timeOrigin (the app maps that onto its own clock). */
export function pageTimeline(): { origin: number; spans: StartSpan[] } {
  const spans: StartSpan[] = [];
  const add = (label: string, start: number, end = start) =>
    spans.push({ label, start: round(start), end: round(Math.max(start, end)) });
  const nav = performance.getEntriesByType("navigation")[0] as PerformanceNavigationTiming | undefined;
  if (nav) {
    add("HTML downloaded", nav.requestStart, nav.responseEnd);
    add("HTML parsed (DOMContentLoaded)", nav.responseEnd, nav.domContentLoadedEventEnd);
  }
  const resources = performance.getEntriesByType("resource") as PerformanceResourceTiming[];
  const assets = resources.filter((r) => /\.(js|css)(\?|$)/.test(r.name));
  if (assets.length > 0) {
    const bytes = assets.reduce((sum, r) => sum + (r.decodedBodySize || 0), 0);
    add(
      `Scripts and styles downloaded (${assets.length} files, ${Math.round(bytes / 1024)} KB)`,
      Math.min(...assets.map((r) => r.startTime)),
      Math.max(...assets.map((r) => r.responseEnd)),
    );
  }
  add("App code running", appCodeAt);
  if (mountedAt >= 0) add("App shell mounted", mountedAt);
  const paint = performance.getEntriesByName("first-contentful-paint")[0];
  if (paint) add("First paint with content", paint.startTime);
  for (const r of resources) {
    let path: string;
    try {
      const url = new URL(r.name);
      if (!url.pathname.startsWith("/api/")) continue;
      path = url.pathname + url.search;
    } catch {
      continue;
    }
    add(`${API_PREFIX}${path.length > 70 ? path.slice(0, 69) + "…" : path}`, r.startTime, r.responseEnd);
  }
  return { origin: performance.timeOrigin, spans };
}

/** Reads a report from the app's JSON; null when it isn't one. */
export function parseStartReport(value: unknown): StartReport | null {
  if (typeof value !== "object" || value === null) return null;
  const total: unknown = Reflect.get(value, "total");
  const spans: unknown = Reflect.get(value, "spans");
  if (typeof total !== "number" || !Array.isArray(spans)) return null;
  const at: unknown = Reflect.get(value, "at");
  return {
    cold: Reflect.get(value, "cold") === true,
    at: typeof at === "number" ? at : 0,
    total,
    spans: spans.flatMap((s: unknown) => {
      if (typeof s !== "object" || s === null) return [];
      const label: unknown = Reflect.get(s, "label");
      const start: unknown = Reflect.get(s, "start");
      const end: unknown = Reflect.get(s, "end");
      return typeof label === "string" && typeof start === "number" && typeof end === "number"
        ? [{ label, start, end }]
        : [];
    }),
  };
}

/** The report as text (for bug reports and the copy button). */
export function startReportText(r: StartReport): string {
  const lines = r.spans.map((s) => {
    const took = s.end > s.start ? ` (${s.end - s.start} ms)` : "";
    return `${String(s.start).padStart(5)}–${String(s.end).padEnd(5)} ${s.label}${took}`;
  });
  return [`Start (${r.cold ? "cold" : "warm"}): ${r.total} ms`, ...lines].join("\n");
}

const API_PREFIX = "API ";

/** The report's steps with its API requests folded into one step per burst
 *  of requests (Settings › About; the text copy keeps every request). */
export function summarizedSpans(r: StartReport): StartSpan[] {
  const out: StartSpan[] = [];
  let burst: { span: StartSpan; count: number } | null = null;
  const close = () => {
    if (!burst) return;
    const n = burst.count;
    out.push({ ...burst.span, label: `Data from the engine (${n} ${n === 1 ? "request" : "requests"})` });
    burst = null;
  };
  for (const s of r.spans) {
    if (!s.label.startsWith(API_PREFIX)) {
      close();
      out.push(s);
    } else if (burst) {
      burst.span = { ...burst.span, end: Math.max(burst.span.end, s.end) };
      burst.count++;
    } else {
      burst = { span: { ...s }, count: 1 };
    }
  }
  close();
  return out;
}
