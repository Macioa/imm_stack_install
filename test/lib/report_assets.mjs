/**
 * The report's styles and its image viewer.
 *
 * The viewer is a <dialog>, so Escape closes it and focus goes back to the picture. A click outside
 * the picture or on × also closes it, and the arrow keys move between pictures.
 *
 * @module test/lib/report_assets
 * @example
 * ```js
 * import { STYLE, VIEWER } from "./report_assets.mjs";
 * const page = `<style>${STYLE}</style>${VIEWER}`;
 * ```
 */
const STYLE = `
:root { color-scheme: light dark; --line: light-dark(#d9dee5, #343b45); --muted: light-dark(#5c6673, #9aa5b3); --bad: light-dark(#b3261e, #ff8a80); --good: light-dark(#1a7f4b, #5fd39a); --warn: light-dark(#8a5a00, #e6b450); }
* { box-sizing: border-box; }
body { font: 14px/1.4 system-ui, sans-serif; margin: 0; padding: 16px 24px 32px; }
header { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 20px; }
h1 { margin: 0; font-size: 1.4rem; } h2 { margin: 20px 0 8px; font-size: 1rem; } p { margin: 0; }
p, small { color: var(--muted); } .summary { font-size: 1rem; font-weight: 600; } .good { color: var(--good); } .bad { color: var(--bad); } .warn { color: var(--warn); } .mark { flex: none; width: 16px; }
ul { list-style: none; margin: 0; padding: 0; } small { display: block; } input { width: 16px; height: 16px; margin: 1px 0 0; accent-color: #1a7f4b; flex: none; }
.cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(140px, 1fr)); gap: 12px; }
.cards li { border: 1px solid var(--line); border-radius: 8px; overflow: hidden; }
.label { display: flex; gap: 8px; padding: 8px; overflow-wrap: anywhere; }
.cards a { display: block; cursor: zoom-in; border-bottom: 1px solid var(--line); } .cards a:focus-visible { outline: 3px solid var(--good); outline-offset: -3px; }
.cards img { display: block; width: 100%; aspect-ratio: 64 / 45; object-fit: cover; }
.columns { display: flex; flex-wrap: wrap; gap: 0 32px; } .columns section { flex: 1 1 250px; min-width: 0; } .columns .times { flex-basis: 400px; }
.rows li { display: flex; gap: 8px; padding: 5px 0; } .rows li, tr { border-top: 1px solid var(--line); } .rows span { flex: 1; overflow-wrap: anywhere; }
table { width: 100%; border-collapse: collapse; } td, th { padding: 5px 0; text-align: left; } td:last-child, th:last-child, .time { text-align: right; white-space: nowrap; padding-left: 12px; font-variant-numeric: tabular-nums; }
code { font-size: .8rem; overflow-wrap: anywhere; } tfoot { font-weight: 600; }
dialog { width: 100vw; height: 100dvh; max-width: none; max-height: none; margin: 0; padding: 12px; border: 0; background: #000e; color: #fff; }
dialog[open] { display: grid; grid-template: auto minmax(0, 1fr) / auto minmax(0, 1fr) auto; gap: 8px; align-items: center; }
dialog p { grid-column: 1 / 3; color: #fff; font-size: 1rem; } dialog img { max-width: 100%; max-height: 100%; margin: auto; border-radius: 6px; }
dialog button { width: 44px; height: 44px; border: 0; border-radius: 50%; background: #fff3; color: #fff; font-size: 1.5rem; line-height: 1; cursor: pointer; } dialog button:hover { background: #fff5; }`;

const VIEWER = `<dialog aria-label="Screenshot"><p></p><button type="button" data-do="close" aria-label="Close">×</button>
<button type="button" data-do="previous" aria-label="Previous">‹</button><img alt=""><button type="button" data-do="next" aria-label="Next">›</button></dialog>
<script>
const viewer = document.querySelector("dialog"),
  links = [...document.querySelectorAll(".cards a")],
  KEYS = { ArrowLeft: "previous", ArrowRight: "next" };
const show = (index) => {
  const link = links.at(index % links.length),
    image = viewer.querySelector("img");
  viewer.dataset.index = links.indexOf(link);
  image.src = link.href;
  image.alt = viewer.querySelector("p").textContent = link.querySelector("img").alt;
};
const act = (action) => {
  const index = Number(viewer.dataset.index);
  switch (action) {
    case "previous": return show(index - 1);
    case "next": return show(index + 1);
    case "close": return viewer.close();
  }
};
links.forEach((link, index) =>
  link.addEventListener("click", (event) => {
    event.preventDefault();
    show(index);
    viewer.showModal();
  }),
);
viewer.addEventListener("click", ({ target }) => act(target.dataset.do || (target.matches("img") ? "" : "close")));
viewer.addEventListener("keydown", ({ key }) => act(KEYS[key]));
</script>`;

export { STYLE, VIEWER };
