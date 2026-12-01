// Three-way merge of note bodies, line by line (diff3): two people edited
// the same note from a common version; changes to different lines combine,
// changes to the same lines are a conflict. Used when a save finds the note
// changed on the server since the editor loaded it.

/** The merged text, or null when both sides changed the same lines. */
export function merge3(base: string, ours: string, theirs: string): string | null {
  if (ours === theirs || theirs === base) return ours;
  if (ours === base) return theirs;
  const O = base.split("\n");
  const A = ours.split("\n");
  const B = theirs.split("\n");
  const ma = matchLines(O, A);
  const mb = matchLines(O, B);
  if (!ma || !mb) return null;

  const out: string[] = [];
  let o = 0;
  let ia = 0;
  let ib = 0;
  // A chunk between two lines all three versions share: take the side that
  // changed it; both changing it the same way is fine too.
  const resolve = (oc: string[], ac: string[], bc: string[]): boolean => {
    if (same(ac, oc)) out.push(...bc);
    else if (same(bc, oc) || same(ac, bc)) out.push(...ac);
    else return false;
    return true;
  };
  for (;;) {
    let j = o;
    while (j < O.length && !(ma[j] >= ia && mb[j] >= ib)) j++;
    if (j === O.length) {
      if (!resolve(O.slice(o), A.slice(ia), B.slice(ib))) return null;
      break;
    }
    if (j === o && ma[j] === ia && mb[j] === ib) {
      out.push(O[j]);
      o++;
      ia++;
      ib++;
      continue;
    }
    if (!resolve(O.slice(o, j), A.slice(ia, ma[j]), B.slice(ib, mb[j]))) return null;
    o = j;
    ia = ma[j];
    ib = mb[j];
  }
  return out.join("\n");
}

function same(x: string[], y: string[]): boolean {
  return x.length === y.length && x.every((line, i) => line === y[i]);
}

// Bigger than this (after trimming the common start and end) the quadratic
// LCS gets slow: treat it as a conflict instead of freezing the tab.
const MAX_CELLS = 4_000_000;

/** For each line of `from`, the index of its partner in `to` along a longest
 *  common subsequence (-1: no partner), or null when the texts are too big. */
function matchLines(from: string[], to: string[]): Int32Array | null {
  const m = new Int32Array(from.length).fill(-1);
  let start = 0;
  while (start < from.length && start < to.length && from[start] === to[start]) {
    m[start] = start;
    start++;
  }
  let endF = from.length;
  let endT = to.length;
  while (endF > start && endT > start && from[endF - 1] === to[endT - 1]) {
    endF--;
    endT--;
    m[endF] = endT;
  }
  const n = endF - start;
  const k = endT - start;
  if (n === 0 || k === 0) return m;
  if (n * k > MAX_CELLS) return null;
  // lens[i][j] = LCS length of from[start+i..endF) and to[start+j..endT).
  const w = k + 1;
  const lens = new Int32Array((n + 1) * w);
  for (let i = n - 1; i >= 0; i--) {
    for (let j = k - 1; j >= 0; j--) {
      lens[i * w + j] =
        from[start + i] === to[start + j]
          ? lens[(i + 1) * w + j + 1] + 1
          : Math.max(lens[(i + 1) * w + j], lens[i * w + j + 1]);
    }
  }
  let i = 0;
  let j = 0;
  while (i < n && j < k) {
    if (from[start + i] === to[start + j]) {
      m[start + i] = start + j;
      i++;
      j++;
    } else if (lens[(i + 1) * w + j] >= lens[i * w + j + 1]) i++;
    else j++;
  }
  return m;
}
