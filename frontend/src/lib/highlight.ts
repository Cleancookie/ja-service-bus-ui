// A selection highlight that travels, ported from ja-db's Highlight.tsx.
//
// One pill per list slides to whatever carries `data-highlight`, instead of a
// background switching off in one row and on in another. Items marked
// `data-item` also get a dimmer hover pill that follows the pointer. Use on the
// list's scroller:
//
//   <div use:highlight>
//     <div data-item data-highlight={isCurrent || undefined}>…</div>
//   </div>
//
// Items need `position: relative` to paint above the pills.

interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** A quick return picks the hover pill up where it faded; a later one starts from the selection. */
const RESUME_MS = 2000;

export function highlight(host: HTMLElement) {
  const pill = makePill("highlight-pill highlight-select");
  const hoverPill = makePill("highlight-pill highlight-hover highlight-pill-moves");
  host.prepend(pill, hoverPill);
  if (getComputedStyle(host).position === "static") host.style.position = "relative";

  let last: Rect | null = null;
  let hovered: HTMLElement | null = null;
  let leftAt = -Infinity;
  let frame = 0;

  const selected = () => host.querySelector<HTMLElement>("[data-highlight]");

  function measure() {
    const target = selected();
    const next = target ? rectIn(host, target) : null;
    if (!next) {
      pill.style.opacity = "0";
      pill.classList.remove("highlight-pill-moves");
      last = null;
      return;
    }
    if (last && same(last, next)) return;
    const first = !last;
    last = next;
    place(pill, next, !first && pill.classList.contains("highlight-pill-moves"));
    pill.style.opacity = "1";
    // The first placement is instant; movement turns on a frame later, so the
    // pill never flies in from the corner when a list mounts.
    if (first) {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => pill.classList.add("highlight-pill-moves"));
    }
  }

  function hover(item: HTMLElement | null, glide = true) {
    if (!item?.isConnected) {
      if (hovered) leftAt = performance.now();
      hovered = null;
      hoverPill.style.opacity = "0";
      return;
    }
    hovered = item;
    const to = rectIn(host, item);
    if (getComputedStyle(hoverPill).opacity === "0" && performance.now() - leftAt > RESUME_MS) {
      const from = selected();
      place(hoverPill, from ? rectIn(host, from) : to, false);
      void hoverPill.offsetWidth;
    }
    place(hoverPill, to, glide);
    hoverPill.style.opacity = "1";
  }

  function remeasure() {
    measure();
    if (hovered) hover(hovered, false);
  }

  // A scroll moves the target without a change; the pills follow at once
  // rather than springing after it.
  function scrolled() {
    pill.classList.remove("highlight-pill-moves");
    remeasure();
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => pill.classList.add("highlight-pill-moves"));
  }

  function over(e: PointerEvent) {
    const item = (e.target as Element).closest<HTMLElement>("[data-item]");
    if (item && item !== hovered && host.contains(item)) hover(item);
  }
  const leave = () => hover(null);

  const resized = new ResizeObserver(remeasure);
  resized.observe(host);
  const marked = new MutationObserver(remeasure);
  marked.observe(host, { subtree: true, childList: true, attributeFilter: ["data-highlight"] });
  host.addEventListener("scroll", scrolled, { passive: true });
  host.addEventListener("pointerover", over);
  host.addEventListener("pointerleave", leave);
  measure();

  return {
    destroy() {
      cancelAnimationFrame(frame);
      resized.disconnect();
      marked.disconnect();
      host.removeEventListener("scroll", scrolled);
      host.removeEventListener("pointerover", over);
      host.removeEventListener("pointerleave", leave);
      pill.remove();
      hoverPill.remove();
    },
  };
}

function makePill(className: string): HTMLDivElement {
  const el = document.createElement("div");
  el.className = className;
  el.setAttribute("aria-hidden", "true");
  el.style.opacity = "0";
  return el;
}

/** Where `target` sits in `host`'s scrolled content box. */
function rectIn(host: HTMLElement, target: HTMLElement): Rect {
  const b = host.getBoundingClientRect();
  const t = target.getBoundingClientRect();
  return {
    x: t.left - b.left + host.scrollLeft,
    y: t.top - b.top + host.scrollTop,
    w: t.width,
    h: t.height,
  };
}

function place(el: HTMLElement, r: Rect, glide: boolean) {
  el.classList.toggle("highlight-pill-moves", glide);
  el.style.width = `${r.w}px`;
  el.style.height = `${r.h}px`;
  el.style.transform = `translate3d(${r.x}px, ${r.y}px, 0)`;
}

function same(a: Rect, b: Rect): boolean {
  return a.x === b.x && a.y === b.y && a.w === b.w && a.h === b.h;
}
