// The homepage's one piece of motion: the map stacks up from the bottom layer, then the
// card walks once through the written chapters and comes back to the first, unless the reader acts first.
// Everything here is an addition: without it the map, its links and the first card are already in the page.
(() => {
  const map = document.getElementById("map");
  // Tells the inline script in the map that the build-up is in hand, so it does not reveal the map itself.
  map.dataset.live = "1";
  const card = document.getElementById("card");
  const { cards, tour } = JSON.parse(document.getElementById("map-data").textContent);
  const blocks = [...map.querySelectorAll(".block")];

  // Built with DOM nodes, not innerHTML, so the card text from map.json is never parsed as markup.
  const element = (tag, className, text) => {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text) node.textContent = text;
    return node;
  };

  // The card the template rendered; hover, focus and click on one block all arrive, and the card must not flicker.
  let shown = map.querySelector(".block.on")?.dataset.k;
  function show(key) {
    if (key === shown) return;
    shown = key;
    const entry = cards[key];
    const parts = [element("div", "where", entry.where), element("h2", "", entry.title)];
    if (entry.picture) {
      const picture = element("img", "picture");
      picture.src = entry.picture;
      picture.alt = "";
      parts.push(picture);
    }
    parts.push(element("p", "", entry.solves), element("div", "pi", "pi 里在 " + entry.pi));
    if (entry.href) {
      const read = element("a", "button", "读这一章");
      read.href = entry.href;
      parts.push(read);
    } else {
      parts.push(element("div", "soon", "还没写。写好了这一块会变成实心。"));
    }
    card.classList.add("swap");
    card.replaceChildren(...parts);
    requestAnimationFrame(() => requestAnimationFrame(() => card.classList.remove("swap")));
    blocks.forEach((block) => block.classList.toggle("on", block.dataset.k === key));
  }

  const timers = [];
  let settled = false;
  // The first contact ends the motion for good: the map jumps to its finished state so the
  // reader never waits for it, and the tour never starts again.
  function settle() {
    if (settled) return;
    settled = true;
    timers.forEach(clearTimeout);
    map.querySelectorAll(".layer, .start").forEach((part) => part.classList.add("up"));
    card.setAttribute("aria-live", "polite");
  }
  function take(key) {
    settle();
    show(key);
  }

  blocks.forEach((block) => {
    block.addEventListener("mouseenter", () => take(block.dataset.k));
    block.addEventListener("focus", () => take(block.dataset.k));
    block.addEventListener("click", () => take(block.dataset.k));
  });

  // The inline script in the map added .build unless the reader asked for reduced motion.
  if (!map.classList.contains("build")) return;

  // The tour would make a screen reader announce a card every few seconds; it speaks again once the reader takes over.
  card.setAttribute("aria-live", "off");
  const layers = [...map.querySelectorAll(".layer")].reverse();
  layers.forEach((layer, i) => timers.push(setTimeout(() => layer.classList.add("up"), 250 + i * 380)));
  timers.push(setTimeout(() => map.querySelector(".start").classList.add("up"), 250 + layers.length * 380));
  // Any contact with the page, not only with a block, ends the motion: a reader who scrolls or
  // types is reading, and the card must not change under them or under the pointer.
  ["pointerdown", "touchstart", "keydown", "scroll"].forEach((type) => window.addEventListener(type, settle, { once: true, passive: true }));
  card.addEventListener("mouseenter", settle);
  // Below this width the card sits in the page flow and each card has its own height, so every
  // step would move the text the reader is on; the map still builds up, the card stays on the first chapter.
  if (tour.length < 2 || matchMedia("(max-width: 980px)").matches) return;
  // One pass: the second chapter to the last, then back to the first, where the reader starts.
  [...tour.slice(1), tour[0]].forEach((key, i) => timers.push(setTimeout(() => show(key), 4800 + i * 2600)));
})();
