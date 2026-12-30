"use client";

import { X } from "lucide-react";
import { useState, type ReactNode } from "react";

import type { TaskFields, TaskItem, TaskPriority } from "@/lib/api";
import { isValidRepeat, PRIORITIES, REPEAT_PRESETS, repeatLabel } from "@/lib/tasks";
import { DialogButton, FieldLabel, TextInput } from "./collections/formParts";
import { ResponsiveDialog } from "./ResponsiveDialog";

// New task (from the Tasks view: goes into today's daily note) or the
// details of an existing one (any checklist line in any note). Every field
// but the name is optional; they are written into the task's line as
// Dataview fields ([due:: 2027-01-31]).

const CUSTOM = "custom";

type Props = {
  touch: boolean;
  /** Present = edit this task; absent = create. */
  task?: TaskItem | null;
  onClose: () => void;
  onSave: (text: string, fields: TaskFields) => Promise<void>;
};

export function TaskDialog({ touch, task, onClose, onSave }: Props) {
  const [text, setText] = useState(task?.text ?? "");
  const [priority, setPriority] = useState<TaskPriority | "">(task?.priority ?? "");
  const [start, setStart] = useState(task?.start ?? "");
  const [due, setDue] = useState(task?.due ?? "");
  // datetime-local wants "YYYY-MM-DDTHH:MM"; the line has a space.
  const [reminder, setReminder] = useState((task?.reminder ?? "").replace(" ", "T"));
  const initialRepeat = task?.repeat ?? "";
  const [repeatChoice, setRepeatChoice] = useState(
    !initialRepeat ? "" : REPEAT_PRESETS.includes(initialRepeat) ? initialRepeat : CUSTOM,
  );
  const [customRepeat, setCustomRepeat] = useState(REPEAT_PRESETS.includes(initialRepeat) ? "" : initialRepeat);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const repeat = repeatChoice === CUSTOM ? customRepeat.trim().toLowerCase().replace(/\s+/g, " ") : repeatChoice;

  const submit = async () => {
    if (!text.trim()) {
      setError("Give the task a name.");
      return;
    }
    if (start && due && start > due) {
      setError("The start date lies after the due date.");
      return;
    }
    if (repeat && !isValidRepeat(repeat)) {
      setError('Repeat like "every 3 days", "every 2 weeks", "every month" or "every year".');
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await onSave(text.trim(), {
        priority: priority || undefined,
        start: start || undefined,
        due: due || undefined,
        reminder: reminder ? reminder.replace("T", " ").slice(0, 16) : undefined,
        repeat: repeat || undefined,
      });
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not save the task.");
      setSaving(false);
    }
  };

  const selectClass =
    "w-full min-w-0 border border-border bg-muted/40 px-3 text-foreground outline-none transition-colors focus:border-primary focus:bg-background " +
    (touch ? "h-11 rounded-xl text-base" : "h-9 rounded-lg text-sm");

  return (
    <ResponsiveDialog
      touch={touch}
      title={task ? "Edit task" : "New task"}
      subtitle={task ? `In ${task.noteTitle || "Untitled"}` : "Goes into today's daily note"}
      onClose={onClose}
      width={460}
      footer={(close) => (
        <>
          <DialogButton touch={touch} onClick={close}>
            Cancel
          </DialogButton>
          <DialogButton touch={touch} tone="primary" busy={saving} onClick={() => void submit()}>
            {task ? "Save" : "Add task"}
          </DialogButton>
        </>
      )}
    >
      <form
        className="flex flex-col gap-4 pt-1"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <div>
          <FieldLabel htmlFor="task-text">Task</FieldLabel>
          <TextInput
            id="task-text"
            touch={touch}
            autoFocus={!touch}
            value={text}
            placeholder="What needs doing?"
            onChange={(e) => setText(e.target.value)}
          />
        </div>

        <div className="grid grid-cols-2 gap-3">
          <Field label="Start" htmlFor="task-start" value={start} onClear={() => setStart("")}>
            <TextInput id="task-start" touch={touch} type="date" value={start} onChange={(e) => setStart(e.target.value)} />
          </Field>
          <Field label="Due" htmlFor="task-due" value={due} onClear={() => setDue("")}>
            <TextInput id="task-due" touch={touch} type="date" value={due} onChange={(e) => setDue(e.target.value)} />
          </Field>
        </div>

        <div className="grid grid-cols-2 gap-3">
          <div>
            <FieldLabel htmlFor="task-priority">Priority</FieldLabel>
            <select
              id="task-priority"
              className={selectClass}
              value={priority}
              onChange={(e) => setPriority(e.target.value as TaskPriority | "")}
            >
              <option value="">None</option>
              {PRIORITIES.map((p) => (
                <option key={p.value} value={p.value}>
                  {p.label}
                </option>
              ))}
            </select>
          </div>
          <div>
            <FieldLabel htmlFor="task-repeat">Repeat</FieldLabel>
            <select id="task-repeat" className={selectClass} value={repeatChoice} onChange={(e) => setRepeatChoice(e.target.value)}>
              <option value="">Never</option>
              {REPEAT_PRESETS.map((r) => (
                <option key={r} value={r}>
                  {repeatLabel(r)}
                </option>
              ))}
              <option value={CUSTOM}>Custom…</option>
            </select>
          </div>
        </div>
        {repeatChoice === CUSTOM && (
          <div className="-mt-2">
            <TextInput
              touch={touch}
              aria-label="Custom repeat"
              value={customRepeat}
              placeholder="every 3 days"
              onChange={(e) => setCustomRepeat(e.target.value)}
            />
          </div>
        )}
        {repeat && (
          <p className="-mt-2 text-xs text-muted-foreground">
            Ticking it off adds the next one with its dates moved on.
          </p>
        )}

        <Field label="Reminder" htmlFor="task-reminder" value={reminder} onClear={() => setReminder("")}>
          <TextInput
            id="task-reminder"
            touch={touch}
            type="datetime-local"
            value={reminder}
            onChange={(e) => setReminder(e.target.value)}
          />
        </Field>
        {reminder && (
          <p className="-mt-2 text-xs text-muted-foreground">Shown in Nexote when the time comes, while the app is open.</p>
        )}

        {error && <p className="text-sm text-red-600 dark:text-red-400">{error}</p>}
        {/* Enter in a field submits. */}
        <button type="submit" hidden />
      </form>
    </ResponsiveDialog>
  );
}

function Field({
  label,
  htmlFor,
  value,
  onClear,
  children,
}: {
  label: string;
  htmlFor: string;
  value: string;
  onClear: () => void;
  children: ReactNode;
}) {
  return (
    <div className="min-w-0">
      <div className="flex items-center justify-between">
        <FieldLabel htmlFor={htmlFor}>{label}</FieldLabel>
        {value && (
          <button
            type="button"
            onClick={onClear}
            aria-label={`Clear ${label.toLowerCase()}`}
            className="-mt-1.5 flex items-center gap-0.5 text-xs text-muted-foreground hover:text-foreground"
          >
            <X size={12} /> Clear
          </button>
        )}
      </div>
      {children}
    </div>
  );
}
