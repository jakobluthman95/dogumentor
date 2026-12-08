type CharRef = { node: Text; offset: number };

export type TextIndex = { text: string; refs: CharRef[] };

const space = /\s/;

export function indexText(root: Node): TextIndex {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
    acceptNode: (n) =>
      n.parentElement?.closest("[data-dgm-ui]") ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT,
  });
  let text = "";
  const refs: CharRef[] = [];
  for (let node = walker.nextNode() as Text | null; node; node = walker.nextNode() as Text | null) {
    const data = node.data;
    for (let i = 0; i < data.length; i++) {
      if (space.test(data[i])) continue;
      text += data[i];
      refs.push({ node, offset: i });
    }
  }
  return { text, refs };
}

export function findQuote(index: TextIndex, quote: string): Range | null {
  const q = quote.replace(/\s+/g, "");
  if (!q) return null;
  const at = index.text.indexOf(q);
  if (at < 0) return null;
  const start = index.refs[at];
  const end = index.refs[at + q.length - 1];
  const range = document.createRange();
  range.setStart(start.node, start.offset);
  range.setEnd(end.node, end.offset + 1);
  return range;
}

export function sectionOf(range: Range, root: HTMLElement): string {
  let el: Element | null =
    range.startContainer.nodeType === Node.ELEMENT_NODE
      ? (range.startContainer as Element)
      : range.startContainer.parentElement;
  while (el && el.parentElement !== root) el = el.parentElement;
  for (; el; el = el.previousElementSibling) {
    if (/^H[1-6]$/.test(el.tagName)) return el.textContent?.trim() ?? "";
  }
  return "";
}
