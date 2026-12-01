// A click (or tap) into the empty part of a note goes to a writing line
// under the content, never into the title. Two cases used to go wrong:
// - In ProseMirror's bottom padding, the caret went to the nearest text by
//   x position: in a new note, whose only block is the title heading,
//   somewhere in the middle of the title.
// - Below the editor (a short note leaves most of the pane empty) the click
//   hit the layout wrappers: the editor lost focus and typing went nowhere.
//
// Below the last block: the caret goes to the end of the last paragraph, or
// — when the note ends with a heading, list, code block, table, … — into a
// new empty paragraph after it. Clicks beside the text column (the editor is
// centred) go to the line at that height.

import { Plugin, TextSelection } from "prosemirror-state";
import type { EditorView } from "prosemirror-view";

import { blockSelectState } from "./blockSelect";

function lastBlockBottom(view: EditorView): number | null {
  const { doc } = view.state;
  const last = doc.lastChild;
  if (!last) return null;
  const dom = view.nodeDOM(doc.content.size - last.nodeSize);
  return dom instanceof HTMLElement ? dom.getBoundingClientRect().bottom : null;
}

/** Puts the caret on a writing line after the content. */
function caretBelow(view: EditorView): void {
  const { state } = view;
  const { doc, schema } = state;
  const last = doc.lastChild;
  const paragraph = schema.nodes.paragraph;
  let tr = state.tr;
  if (last && last.type === paragraph) {
    tr = tr.setSelection(TextSelection.create(doc, doc.content.size - 1));
  } else if (paragraph) {
    tr = tr.insert(doc.content.size, paragraph.create());
    tr = tr.setSelection(TextSelection.create(tr.doc, tr.doc.content.size - 1));
  }
  view.dispatch(tr.scrollIntoView());
  view.focus();
}

function plainPrimaryClick(view: EditorView, e: MouseEvent): boolean {
  return (
    view.editable &&
    e.button === 0 &&
    !e.shiftKey &&
    !e.metaKey &&
    !e.ctrlKey &&
    !e.altKey &&
    !blockSelectState(view.state).active
  );
}

export const clickBelowPlugin = new Plugin({
  props: {
    handleDOMEvents: {
      // mousedown (also the one browsers send after a tap): decide before
      // ProseMirror and the browser place the caret themselves.
      mousedown(view, e) {
        if (!plainPrimaryClick(view, e)) return false;
        const bottom = lastBlockBottom(view);
        if (bottom === null || e.clientY <= bottom) return false;
        e.preventDefault();
        caretBelow(view);
        return true;
      },
    },
  },
  view(view) {
    // The empty space around and below the text column belongs to the
    // editor's wrappers and scroll container, not to ProseMirror.
    const scroller = view.dom.closest<HTMLElement>(".nexote-editor-scroll, .mob-editor-scroll") ?? view.dom.parentElement;
    if (!scroller) return {};
    const onDown = (e: MouseEvent) => {
      const target = e.target;
      // Only the editor's own wrappers (ancestors of it): not the collection
      // header, buttons or anything else living in the scroll container.
      if (!(target instanceof Node) || view.dom.contains(target) || !target.contains(view.dom)) return;
      if (!plainPrimaryClick(view, e)) return;
      e.preventDefault();
      const bottom = lastBlockBottom(view);
      if (bottom === null || e.clientY > bottom) {
        caretBelow(view);
        return;
      }
      const box = view.dom.getBoundingClientRect();
      const x = Math.min(Math.max(e.clientX, box.left + 1), box.right - 1);
      const hit = view.posAtCoords({ left: x, top: e.clientY });
      if (!hit) return;
      view.dispatch(view.state.tr.setSelection(TextSelection.near(view.state.doc.resolve(hit.pos))));
      view.focus();
    };
    scroller.addEventListener("mousedown", onDown);
    return { destroy: () => scroller.removeEventListener("mousedown", onDown) };
  },
});
