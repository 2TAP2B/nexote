// Task details: Dataview inline fields in the checklist line
// ("- [ ] File taxes [priority:: high] [due:: 2027-01-31]"), the format of
// the Obsidian Tasks plugin's Dataview mode. The backend parses them
// (notes/tasks.go); this file holds what the UI and the editor need.

import type { TaskFields, TaskItem, TaskPriority } from "./api";
import { localDateKey } from "./note-utils";

export const TASK_FIELD_KEYS = ["priority", "repeat", "start", "due", "reminder"] as const;
export type TaskFieldKey = (typeof TASK_FIELD_KEYS)[number];

export const PRIORITIES: { value: TaskPriority; label: string; color: string; rank: number }[] = [
  { value: "highest", label: "Highest", color: "#dc2626", rank: 0 },
  { value: "high", label: "High", color: "#ea580c", rank: 1 },
  { value: "medium", label: "Medium", color: "#ca8a04", rank: 2 },
  { value: "low", label: "Low", color: "#2563eb", rank: 4 },
  { value: "lowest", label: "Lowest", color: "#64748b", rank: 5 },
];

export function priorityInfo(p: string | undefined) {
  return PRIORITIES.find((x) => x.value === p);
}

/** Sort rank: no priority sits between medium and low (like Obsidian Tasks). */
export function priorityRank(p: string | undefined): number {
  return priorityInfo(p)?.rank ?? 3;
}

export const REPEAT_PRESETS = ["every day", "every week", "every 2 weeks", "every month", "every year"];

const REPEAT_RE = /^every(?: (\d+))? (day|week|month|year)s?$/;

export function isValidRepeat(v: string): boolean {
  return REPEAT_RE.test(v.trim().toLowerCase().replace(/\s+/g, " "));
}

/** "every week" → "Weekly", "every 2 days" → "Every 2 days". */
export function repeatLabel(v: string): string {
  const m = REPEAT_RE.exec(v);
  if (!m) return v;
  if (!m[1] || m[1] === "1") return { day: "Daily", week: "Weekly", month: "Monthly", year: "Yearly" }[m[2]] ?? v;
  return `Every ${m[1]} ${m[2]}s`;
}

function parseDay(v: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(v);
  if (!m) return null;
  const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
  return Number.isNaN(d.getTime()) ? null : d;
}

function addMonths(d: Date, n: number): Date {
  const first = new Date(d.getFullYear(), d.getMonth() + n, 1);
  const last = new Date(first.getFullYear(), first.getMonth() + 1, 0).getDate();
  return new Date(first.getFullYear(), first.getMonth(), Math.min(d.getDate(), last));
}

/**
 * The fields of a recurring task's next copy: every date moves on by the
 * interval; a task without start/due gets a due date one interval after
 * today. Mirrors NextOccurrence in backend/notes/tasks.go.
 */
export function nextOccurrence(f: TaskFields, today = localDateKey()): TaskFields | null {
  const m = REPEAT_RE.exec(f.repeat ?? "");
  if (!m) return null;
  const n = m[1] ? Number(m[1]) : 1;
  if (n < 1) return null;
  const shift = (d: Date) =>
    m[2] === "day" ? new Date(d.getFullYear(), d.getMonth(), d.getDate() + n)
      : m[2] === "week" ? new Date(d.getFullYear(), d.getMonth(), d.getDate() + 7 * n)
        : addMonths(d, m[2] === "month" ? n : 12 * n);
  const shiftDay = (v: string) => {
    const d = parseDay(v);
    return d ? localDateKey(shift(d)) : v;
  };
  const next: TaskFields = { ...f };
  if (!f.start && !f.due) next.due = shiftDay(today);
  if (f.start) next.start = shiftDay(f.start);
  if (f.due) next.due = shiftDay(f.due);
  if (f.reminder) {
    const [day, time = ""] = f.reminder.split(" ");
    next.reminder = `${shiftDay(day)}${time ? ` ${time}` : ""}`;
  }
  return next;
}

export type TaskGroup = "overdue" | "today" | "upcoming" | "someday" | "later";

/**
 * Where an open task belongs: "later" = its start lies ahead (hidden from the
 * open lists until then), then by due date.
 */
export function taskGroup(t: TaskFields, today = localDateKey()): TaskGroup {
  if (t.start && t.start > today) return "later";
  if (!t.due) return "someday";
  if (t.due < today) return "overdue";
  if (t.due === today) return "today";
  return "upcoming";
}

/** Open tasks in work order: due date first (none last), then priority, then text. */
export function compareTasks(a: TaskItem, b: TaskItem): number {
  const ad = a.due ?? "9999", bd = b.due ?? "9999";
  if (ad !== bd) return ad < bd ? -1 : 1;
  const pr = priorityRank(a.priority) - priorityRank(b.priority);
  if (pr) return pr;
  return a.text.localeCompare(b.text);
}

/** The open tasks the dashboards list: started ones, in work order. */
export function activeOpenTasks(tasks: TaskItem[], today = localDateKey()): TaskItem[] {
  return tasks.filter((t) => !t.checked && taskGroup(t, today) !== "later").sort(compareTasks);
}

/** "Today", "Tomorrow", "Yesterday", weekday within a week ahead, else "31 Jan" (+ year when not this year). */
export function dayLabel(v: string, today = localDateKey()): string {
  const d = parseDay(v);
  const t = parseDay(today);
  if (!d || !t) return v;
  const days = Math.round((d.getTime() - t.getTime()) / 86_400_000);
  if (days === 0) return "Today";
  if (days === 1) return "Tomorrow";
  if (days === -1) return "Yesterday";
  if (days > 1 && days < 7) return d.toLocaleDateString(undefined, { weekday: "long" });
  return d.toLocaleDateString(undefined, {
    day: "numeric",
    month: "short",
    ...(d.getFullYear() !== t.getFullYear() ? { year: "numeric" } : {}),
  });
}

/** A reminder as "Today 09:00" / "31 Jan 09:00". */
export function reminderLabel(v: string, today = localDateKey()): string {
  const [day, time = ""] = v.split(" ");
  return `${dayLabel(day, today)}${time ? ` ${time}` : ""}`;
}

/** A reminder's moment, local time; null when unreadable. */
export function reminderTime(v: string): number | null {
  const m = /^(\d{4})-(\d{2})-(\d{2}) (\d{2}):(\d{2})$/.exec(v);
  if (!m) return null;
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]), Number(m[4]), Number(m[5])).getTime();
}
