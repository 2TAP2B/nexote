// Task details in the rich editor: Dataview inline fields in a line
// ("[due:: 2027-01-31]", "[priority:: high]", "[repeat:: every week]",
// "[start:: …]", "[reminder:: 2027-01-30 09:00]") become small chips. Without
// this the serializer escapes the bracket ("\[due:: …]") and the field is
// lost once the note is edited. A click on a chip opens the matching picker
// (date, date + time, priority, repeat); clearing it removes the field.
// Ticking a recurring task adds its next copy above it, unticked, with its
// dates moved on (like the Tasks view, notes/tasks.go SetTaskChecked).

import { InputRule } from "@milkdown/kit/prose/inputrules";
import type { Node as ProseNode } from "@milkdown/kit/prose/model";
import { Plugin, PluginKey } from "@milkdown/kit/prose/state";
import { $inputRule, $node, $prose, $remark, $view } from "@milkdown/kit/utils";

import type { TaskFields } from "@/lib/api";
import { localDateKey } from "@/lib/note-utils";
import {
  dayLabel,
  nextOccurrence,
  priorityInfo,
  PRIORITIES,
  REPEAT_PRESETS,
  reminderLabel,
  repeatLabel,
  TASK_FIELD_KEYS,
  type TaskFieldKey,
} from "@/lib/tasks";

const FIELD_RE = /\[(start|due|priority|reminder|repeat)::[ \t]*([^\]\n]*?)[ \t]*\]/g;

type MdNode = { type: string; value?: string; children?: MdNode[]; key?: string; fieldValue?: string };

function remarkTaskFields(this: { data: () => Record<string, unknown> }) {
  const data = this.data();
  const extensions = (data.toMarkdownExtensions as unknown[] | undefined) ?? [];
  extensions.push({
    handlers: {
      taskField: (node: MdNode) => `[${node.key ?? ""}:: ${node.fieldValue ?? ""}]`,
    },
  });
  data.toMarkdownExtensions = extensions;

  const skip: Record<string, true> = { code: true, inlineCode: true, link: true, linkReference: true, html: true };
  const walk = (node: MdNode) => {
    if (!node.children || skip[node.type]) return;
    const next: MdNode[] = [];
    for (const child of node.children) {
      if (child.type !== "text" || !child.value?.includes("::")) {
        walk(child);
        next.push(child);
        continue;
      }
      let last = 0;
      for (const m of child.value.matchAll(FIELD_RE)) {
        const at = m.index ?? 0;
        if (at > last) next.push({ type: "text", value: child.value.slice(last, at) });
        next.push({ type: "taskField", key: m[1], fieldValue: m[2] });
        last = at + m[0].length;
      }
      if (last < child.value.length) next.push({ type: "text", value: child.value.slice(last) });
    }
    node.children = next;
  };
  return (tree: MdNode) => walk(tree);
}

export const taskFieldRemark = $remark("nexote-task-fields", () => remarkTaskFields as never);

export const taskFieldNode = $node("task_field", () => ({
  group: "inline",
  inline: true,
  atom: true,
  selectable: true,
  attrs: { key: { default: "due" }, value: { default: "" } },
  parseDOM: [
    {
      tag: "span[data-task-field]",
      getAttrs: (dom: HTMLElement) => ({
        key: dom.getAttribute("data-task-field") ?? "due",
        value: dom.getAttribute("data-value") ?? "",
      }),
    },
  ],
  toDOM: (node: ProseNode) => [
    "span",
    { class: "nexote-task-field", "data-task-field": node.attrs.key, "data-value": node.attrs.value },
    `[${node.attrs.key}:: ${node.attrs.value}]`,
  ],
  leafText: (node: ProseNode) => `[${node.attrs.key}:: ${node.attrs.value}]`,
  parseMarkdown: {
    match: (node) => node.type === "taskField",
    runner: (state, node, type) => {
      state.addNode(type, { key: String(node.key ?? "due"), value: String(node.fieldValue ?? "") });
    },
  },
  toMarkdown: {
    match: (node) => node.type.name === "task_field",
    runner: (state, node) => {
      state.addNode("taskField", undefined, undefined, { key: node.attrs.key, fieldValue: node.attrs.value });
    },
  },
}));

// Typing the closing "]" of "[due:: 2027-01-31]" makes the chip.
export const taskFieldInputRule = $inputRule((ctx) =>
  new InputRule(/\[(start|due|priority|reminder|repeat)::[ \t]*([^\]\n]*?)[ \t]*\]$/, (state, match, start, end) => {
    const type = taskFieldNode.type(ctx);
    return state.tr.replaceWith(start, end, type.create({ key: match[1], value: match[2] }));
  }),
);

function chipLabel(key: string, value: string): string {
  const today = localDateKey();
  switch (key) {
    case "due":
      return `Due ${dayLabel(value, today)}`;
    case "start":
      return `Starts ${dayLabel(value, today)}`;
    case "reminder":
      return `⏰ ${reminderLabel(value, today)}`;
    case "priority":
      return `${priorityInfo(value)?.label ?? value} priority`;
    case "repeat":
      return `↻ ${repeatLabel(value)}`;
    default:
      return value;
  }
}

// The chip has no text node (like the wikilink chip): its label is drawn by
// CSS from data-label, so phone keyboards can't copy it into the text. An
// invisible native control on top is the picker.
export const taskFieldView = $view(taskFieldNode, () => (initial, view, getPos) => {
  const dom = document.createElement("span");
  dom.className = "nexote-task-field";
  dom.contentEditable = "false";
  let control: HTMLInputElement | HTMLSelectElement;
  const key = String(initial.attrs.key) as TaskFieldKey;
  if (key === "priority" || key === "repeat") {
    const select = document.createElement("select");
    if (key === "priority") {
      select.add(new Option("No priority (remove)", ""));
      for (const p of PRIORITIES) select.add(new Option(p.label, p.value));
    } else {
      select.add(new Option("Never (remove)", ""));
      for (const r of REPEAT_PRESETS) select.add(new Option(repeatLabel(r), r));
    }
    control = select;
  } else {
    const input = document.createElement("input");
    input.type = key === "reminder" ? "datetime-local" : "date";
    control = input;
  }
  control.className = "nexote-task-field-picker";
  control.tabIndex = -1;
  control.setAttribute("aria-label", `Change ${key}`);
  dom.append(control);

  let node = initial;
  const apply = (n: ProseNode) => {
    const value = String(n.attrs.value);
    dom.dataset.taskField = String(n.attrs.key);
    dom.dataset.label = chipLabel(String(n.attrs.key), value);
    dom.title = `[${n.attrs.key}:: ${value}]`;
    const today = localDateKey();
    dom.dataset.overdue = n.attrs.key === "due" && value < today ? "true" : "false";
    dom.style.setProperty("--task-field-color", n.attrs.key === "priority" ? (priorityInfo(value)?.color ?? "") : "");
    if (control instanceof HTMLSelectElement) {
      if (![...control.options].some((o) => o.value === value)) control.add(new Option(value, value));
      control.value = value;
    } else {
      control.value = n.attrs.key === "reminder" ? value.replace(" ", "T") : value;
    }
    control.disabled = !view.editable;
  };
  apply(node);

  control.addEventListener("change", () => {
    const pos = typeof getPos === "function" ? getPos() : undefined;
    if (pos === undefined) return;
    const raw = control.value;
    const value = node.attrs.key === "reminder" ? raw.replace("T", " ").slice(0, 16) : raw;
    const tr = value
      ? view.state.tr.setNodeMarkup(pos, undefined, { ...node.attrs, value })
      : view.state.tr.delete(pos, pos + node.nodeSize);
    view.dispatch(tr);
  });
  // Desktop browsers open a date picker only from its icon; open it on any
  // click on the chip.
  dom.addEventListener("click", () => {
    if (!(control instanceof HTMLInputElement) || control.disabled) return;
    try {
      control.showPicker();
    } catch {
      control.focus();
    }
  });

  return {
    dom,
    update: (next: ProseNode) => {
      if (next.type !== node.type || next.attrs.key !== node.attrs.key) return false;
      node = next;
      apply(next);
      return true;
    },
    stopEvent: (event: Event) => event.target === control || event.type === "mousedown",
    ignoreMutation: () => true,
  };
});

// Ticking a recurring task's checkbox (Crepe sets the list item's `checked`
// with one AttrStep) adds the next occurrence above it. Only that exact
// transaction counts, never a reload of the note's text.
export const taskRepeatPlugin = $prose((ctx) =>
  new Plugin({
    key: new PluginKey("nexote-task-repeat"),
    appendTransaction(trs, oldState, newState) {
      const steps = trs.flatMap((tr) => tr.steps);
      if (steps.length !== 1) return null;
      // By its JSON type: the editor's prosemirror-transform may be another
      // copy than ours, so instanceof can fail.
      const json = steps[0].toJSON() as { stepType?: string; pos?: number; attr?: string; value?: unknown };
      if (json.stepType !== "attr" || json.attr !== "checked" || json.value !== true || typeof json.pos !== "number") return null;
      const step = { pos: json.pos };
      if (oldState.doc.nodeAt(step.pos)?.attrs.checked !== false) return null;
      const item = newState.doc.nodeAt(step.pos);
      const para = item?.firstChild;
      if (!item || item.type.name !== "list_item" || !para?.isTextblock) return null;
      const fieldType = taskFieldNode.type(ctx);
      const fields: TaskFields = {};
      para.forEach((c) => {
        if (c.type === fieldType && TASK_FIELD_KEYS.includes(c.attrs.key)) {
          const k = c.attrs.key as TaskFieldKey;
          if (!fields[k]) (fields as Record<string, string>)[k] = String(c.attrs.value);
        }
      });
      const next = nextOccurrence(fields);
      if (!next) return null;
      const children: ProseNode[] = [];
      para.forEach((c) => {
        children.push(
          c.type === fieldType && next[c.attrs.key as TaskFieldKey]
            ? fieldType.create({ key: c.attrs.key, value: next[c.attrs.key as TaskFieldKey] })
            : c,
        );
      });
      if (next.due && !fields.due) children.push(newState.schema.text(" "), fieldType.create({ key: "due", value: next.due }));
      const copy = item.type.create({ ...item.attrs, checked: false }, para.type.create(para.attrs, children));
      return newState.tr.insert(step.pos, copy);
    },
  }),
);

export const taskFieldPlugins = [taskFieldRemark, taskFieldNode, taskFieldView, taskFieldInputRule, taskRepeatPlugin].flat();
