// The homepage's one piece of motion: the map stacks up from the bottom layer, then the
// card walks through the written chapters until the reader points at or focuses a block.
// Everything here is an addition: without it the map, its links and the first card are already in the page.
(() => {
  const map = document.getElementById("map");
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

  function show(key) {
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
  let touched = false;
  // The first contact ends the motion for good: the map jumps to its finished state so the
  // reader never waits for it, and the tour never starts again.
  function take(key) {
    if (!touched) {
      touched = true;
      timers.forEach((timer) => { clearTimeout(timer); clearInterval(timer); });
      map.querySelectorAll(".layer, .start").forEach((part) => part.classList.add("up"));
      card.setAttribute("aria-live", "polite");
    }
    show(key);
  }

  blocks.forEach((block) => {
    // Written blocks are links and focusable already; unwritten ones are reached by keyboard too.
    if (!block.hasAttribute("href")) block.tabIndex = 0;
    block.addEventListener("mouseenter", () => take(block.dataset.k));
    block.addEventListener("focus", () => take(block.dataset.k));
    block.addEventListener("click", () => take(block.dataset.k));
  });

  if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;

  // The tour would make a screen reader announce a card every few seconds; it speaks again once the reader takes over.
  card.setAttribute("aria-live", "off");
  map.classList.add("build");
  const layers = [...map.querySelectorAll(".layer")].reverse();
  layers.forEach((layer, i) => timers.push(setTimeout(() => layer.classList.add("up"), 250 + i * 380)));
  timers.push(setTimeout(() => map.querySelector(".start").classList.add("up"), 250 + layers.length * 380));
  if (tour.length < 2) return;
  let at = 0;
  timers.push(setTimeout(() => {
    timers.push(setInterval(() => { at = (at + 1) % tour.length; show(tour[at]); }, 2600));
  }, 2200));
})();
