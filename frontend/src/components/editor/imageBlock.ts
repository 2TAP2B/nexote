import { expectDomTypeError } from "@milkdown/kit/exception";
import { $nodeSchema } from "@milkdown/kit/utils";

// Crepe's image block (an image alone in its paragraph) keeps its display
// size ("ratio") in the markdown alt text: it reads `![…](url)`'s alt as a
// number and always writes `alt = ratio.toFixed(2)`. Every real alt text —
// "Diagram of the setup" — became "1.00" on the next save.
//
// This schema replaces Crepe's under the same name (`$node` upserts by id,
// and it is used after Crepe's), with the same attrs plus `alt`:
//   - parse: an alt that looks like Crepe's ratio ("1.00", "0.75") is the
//     ratio; anything else is the alt text (ratio 1);
//   - write: the alt text when there is one; else the ratio when the image
//     was resized; else nothing (`![](url)`), which also cleans up the
//     "1.00" alts earlier saves left behind.
// A resized image that also has alt text keeps its alt text; the size
// isn't written then (markdown has no place for both).

const IMAGE_DATA_TYPE = "image-block";
/** What Crepe writes for a size: always two decimals. */
const RATIO_ALT = /^\d+\.\d{2}$/;

export const imageBlockAltSchema = $nodeSchema("image-block", () => ({
  inline: false,
  group: "block",
  selectable: true,
  draggable: true,
  isolating: true,
  marks: "",
  atom: true,
  priority: 100,
  attrs: {
    src: { default: "", validate: "string" },
    caption: { default: "", validate: "string" },
    ratio: { default: 1, validate: "number" },
    alt: { default: "", validate: "string" },
  },
  parseDOM: [
    {
      tag: `img[data-type="${IMAGE_DATA_TYPE}"]`,
      getAttrs: (dom) => {
        if (!(dom instanceof HTMLElement)) throw expectDomTypeError(dom);
        return {
          src: dom.getAttribute("src") || "",
          caption: dom.getAttribute("caption") || "",
          ratio: Number(dom.getAttribute("ratio") ?? 1),
          alt: dom.getAttribute("alt") || "",
        };
      },
    },
  ],
  toDOM: (node) => ["img", { "data-type": IMAGE_DATA_TYPE, ...node.attrs }],
  parseMarkdown: {
    match: ({ type }) => type === "image-block",
    runner: (state, node, type) => {
      const raw = typeof node.alt === "string" ? node.alt.trim() : "";
      let ratio = 1;
      let alt = raw;
      if (RATIO_ALT.test(raw)) {
        alt = "";
        ratio = Number(raw);
        if (!Number.isFinite(ratio) || ratio <= 0) ratio = 1;
      }
      state.addNode(type, {
        src: typeof node.url === "string" ? node.url : "",
        caption: typeof node.title === "string" ? node.title : "",
        ratio,
        alt,
      });
    },
  },
  toMarkdown: {
    match: (node) => node.type.name === "image-block",
    runner: (state, node) => {
      const ratio = Number.parseFloat(node.attrs.ratio);
      const alt: string = node.attrs.alt || (Number.isFinite(ratio) && ratio !== 1 ? ratio.toFixed(2) : "");
      state.openNode("paragraph");
      state.addNode("image", undefined, undefined, {
        title: node.attrs.caption,
        url: node.attrs.src,
        alt,
      });
      state.closeNode();
    },
  },
}));
