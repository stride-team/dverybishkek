const labels = {
  ru: [
    "Быстрая связь",
    "Закрыть контакты",
    "Написать в WhatsApp",
    "Позвонить",
    "Магазин в 2ГИС",
    "Наверх",
  ],
  ky: [
    "Ыкчам байланыш",
    "Байланыштарды жабуу",
    "WhatsApp аркылуу жазуу",
    "Чалуу",
    "2ГИСтен көрүү",
    "Жогору",
  ],
  en: [
    "Quick contacts",
    "Close contacts",
    "Message on WhatsApp",
    "Call",
    "View on 2GIS",
    "Back to top",
  ],
};
const paths = {
  menu: "M5 15H3V3h14v12H9l-4 4z M20 8h1v13l-4-3h-5",
  close: "M5 5l14 14M5 19L19 5",
  top: "M12 21V3M4 11l8-8 8 8",
  whatsapp:
    "M3.8 16.8a9.5 9.5 0 1 1 3.4 3.4l-5 1.5z M8 7l2 3-1 1q1.5 3 4 4l1-1 3 1.5q-1 3-4.5 1Q6 13 7 8z",
  phone: "M4 3h4l2 5-2 2q2 4 6 6l2-2 5 2v4q0 2-4 1C10 19 5 14 3 7Q2 3 4 3Z",
  instagram:
    "M8 3h8q5 0 5 5v8q0 5-5 5H8q-5 0-5-5V8q0-5 5-5Z M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0 M17.5 6.5h.1",
  map: "M12 22S4 14 4 9a8 8 0 1 1 16 0q0 5-8 13Z M15 9a3 3 0 1 1-6 0 3 3 0 0 1 6 0",
};
/*!
ISC License

Copyright (c) 2026 Lucide Icons and Contributors

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.

---

The following Lucide icons are derived from the Feather project:

arrow-up, phone, x

The MIT License (MIT) (for the icons listed above)

Copyright (c) 2013-present Cole Bemis

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
*/
const rounded = {
  menu: "M16 10a2 2 0 0 1-2 2H6.828a2 2 0 0 0-1.414.586l-2.202 2.202A.71.71 0 0 1 2 14.286V4a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z M20 9a2 2 0 0 1 2 2v10.286a.71.71 0 0 1-1.212.502l-2.202-2.202A2 2 0 0 0 17.172 19H10a2 2 0 0 1-2-2v-1",
  close: "M18 6 6 18 M6 6 18 18",
  phone:
    "M13.832 16.568a1 1 0 0 0 1.213-.303l.355-.465A2 2 0 0 1 17 15h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2A18 18 0 0 1 2 4a2 2 0 0 1 2-2h3a2 2 0 0 1 2 2v3a2 2 0 0 1-.8 1.6l-.468.351a1 1 0 0 0-.292 1.233 14 14 0 0 0 6.392 6.384",
  top: "m5 12 7-7 7 7 M12 19V5",
};
function shape(tag, attrs) {
  const node = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [name, value] of Object.entries(attrs))
    node.setAttribute(name, value);
  return node;
}
function icon(key, gorenje = false) {
  const svg = shape("svg", {
    viewBox: gorenje && key === "map" ? "0 0 48 48" : "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    "stroke-width": gorenje ? 2 : 1.85,
    "stroke-linecap": "round",
    "stroke-linejoin": "round",
    "aria-hidden": true,
  });
  const path = (d, attrs = {}) => shape("path", { d, ...attrs });
  if (!gorenje) svg.append(path(paths[key]));
  else if (key === "map") {
    svg.setAttribute("stroke", "none");
    svg.append(
      path("M0 33 48 17v31H0Z", { fill: "#26b455" }),
      path("m37 0 11 0v18l-6 2Z", { fill: "#ffbd38" }),
      path("m-2 34 52-17M36-2l7 22M9 30l7 21", {
        stroke: "#fff",
        "stroke-width": 3.5,
      }),
      path("M24 39c-2-3.5-11-11-11-18a11 11 0 1 1 22 0c0 7-9 14.5-11 18Z", {
        fill: "#192942",
        stroke: "#fff",
        "stroke-width": 2.2,
      }),
      shape("circle", { cx: 24, cy: 21, r: 4.3, fill: "#fff" }),
    );
  } else if (key === "instagram") {
    svg.append(
      shape("rect", { x: 2.6, y: 2.6, width: 18.8, height: 18.8, rx: 5.5 }),
      shape("circle", { cx: 12, cy: 12, r: 4.4 }),
      shape("circle", {
        cx: 17.6,
        cy: 6.55,
        r: 1.22,
        fill: "currentColor",
        stroke: "none",
      }),
    );
  } else if (key === "whatsapp") {
    svg.setAttribute("stroke", "none");
    svg.setAttribute("fill", "currentColor");
    svg.append(
      path(
        "M12.09 1a10.92 10.92 0 0 0-9.53 16.26L1 23l5.86-1.54A10.92 10.92 0 1 0 12.09 1Zm0 1.94A8.98 8.98 0 1 1 7 19.42l-3.24.85.87-3.16a8.98 8.98 0 0 1 7.46-14.17Z",
        { "fill-rule": "evenodd" },
      ),
      path(
        "M9.02 6.89c-.18-.4-.32-.42-.67-.42h-.63c-.33 0-.62.18-.88.46-.57.6-1 1.39-1 2.38 0 1.54 1.06 3.14 2.12 4.4 1.36 1.6 3.4 3.2 6.01 3.9 1.22.32 2.34.18 3.19-.45.63-.47 1.05-1.18 1.05-2 0-.26-.08-.36-.37-.5l-2.6-1.23c-.29-.12-.48-.07-.64.15l-1.11 1.33c-.16.2-.36.23-.6.12a9.4 9.4 0 0 1-4.18-3.66c-.13-.24-.06-.4.1-.57l.86-1.06c.14-.2.2-.38.09-.64Z",
      ),
    );
  } else {
    if (key === "phone") {
      svg.setAttribute("fill", "currentColor");
      svg.setAttribute("stroke-width", 1.3);
    }
    svg.append(path(rounded[key]));
  }
  return svg;
}
function number(value) {
  if (!value) return "";
  if (!/^\+?[\d ()-]+$/.test(value)) throw Error("Use an international number");
  const digits = value.replace(/\D/g, "");
  if (!/^[1-9]\d{6,14}$/.test(digits)) throw Error("Include the country code");
  return digits;
}
function website(value) {
  if (!value) return "";
  const url = new URL(value);
  if (url.protocol !== "https:" || url.username || url.password)
    throw Error("Expected a public HTTPS link");
  return url.href;
}
const noop = () => {};
export function mountQuickContacts(options = {}) {
  if (
    typeof document === "undefined" ||
    document.querySelector("[data-quick-contacts]")
  )
    return noop;
  const gorenje = options.preset === "gorenje";
  const {
    whatsapp,
    phone,
    instagram,
    map,
    message = "",
    lang = document.documentElement.lang,
    topAfter = gorenje ? null : 400,
    avoid = "main :is(button,a,input,select,textarea,summary),[data-quick-avoid]",
  } = options;
  const language = lang.toLowerCase().split("-")[0];
  const [openText, closeText, wa, call, place, top] =
    labels[language] || labels.en;
  const text = {
    open: gorenje && language === "ky" ? "Тез байланыш" : openText,
    close: closeText,
    whatsapp: wa,
    phone: call,
    instagram: "Instagram",
    map: gorenje && language === "ky" ? "Дүкөн 2ГИСте" : place,
    top,
    ...options.labels,
  };
  const waBase = whatsapp && "https://wa.me/" + number(whatsapp);
  function whatsappUrl() {
    const greeting = typeof message === "function" ? message() : message;
    return waBase + (greeting ? "?text=" + encodeURIComponent(greeting) : "");
  }
  const links = [
    ["whatsapp", waBase && whatsappUrl(), "WhatsApp", text.whatsapp],
    [
      "phone",
      phone && "tel:+" + number(phone),
      phone,
      text.phone + " " + phone,
    ],
    ["instagram", website(instagram), text.instagram, text.instagram],
    ["map", website(map), text.map, text.map],
  ].filter((item) => item[1]);
  if (!links.length) return noop;
  const root = document.createElement("nav"),
    trigger = document.createElement("button"),
    list = document.createElement("div");
  root.setAttribute("aria-label", text.open);
  root.setAttribute("data-quick-contacts", gorenje ? "gorenje" : "");
  if (gorenje) trigger.append(icon("menu", true), icon("close", true));
  list.id = "stride-quick-list";
  trigger.type = "button";
  trigger.setAttribute("aria-controls", list.id);
  root.append(trigger, list);
  let open = false;
  function expand(value) {
    open = value;
    root.toggleAttribute("data-open", open);
    trigger.setAttribute("aria-expanded", String(open));
    trigger.setAttribute("aria-label", open ? text.close : text.open);
    if (!gorenje) trigger.replaceChildren(icon(open ? "close" : "menu"));
    if (open) fitOpenMenu();
    else if (root.isConnected) layout();
  }
  expand(false);
  function item(key, href, label, name) {
    const el = document.createElement(href ? "a" : "button");
    el.dataset.quick = key;
    el.setAttribute("aria-label", name);
    const caption = document.createElement("span");
    caption.textContent = label;
    el.append(caption, icon(key, gorenje));
    if (href) {
      el.href = href;
      if (key !== "phone") {
        el.target = "_blank";
        el.rel = "noopener noreferrer";
      }
    } else el.type = "button";
    list.append(el);
    return el;
  }
  for (const args of links) item(...args);
  const up = item("top", "", text.top, text.top);
  up.hidden = true;
  const controller = new AbortController();
  const on = (el, event, fn) =>
    el.addEventListener(event, fn, { signal: controller.signal });
  if (waBase && typeof message === "function") {
    const chat = list.querySelector('[data-quick="whatsapp"]');
    for (const event of ["focus", "pointerdown", "click"])
      on(chat, event, () => {
        chat.href = whatsappUrl();
      });
  }
  on(trigger, "click", () => expand(!open));
  on(list, "click", (event) => {
    const action = event.target.closest("[data-quick]");
    if (!action) return;
    if (open) {
      expand(false);
      trigger.focus({ preventScroll: true });
    }
    if (action === up) {
      document
        .querySelector("header a[href],main a[href]")
        ?.focus({ preventScroll: true });
      window.scrollTo({
        top: 0,
        behavior: matchMedia("(prefers-reduced-motion:reduce)").matches
          ? "instant"
          : "smooth",
      });
    }
  });
  for (const event of ["focusin", "pointerdown"])
    on(document, event, (e) => {
      if (open && !root.contains(e.target)) expand(false);
    });
  on(document, "keydown", (e) => {
    if (open && e.key === "Escape") {
      expand(false);
      trigger.focus({ preventScroll: true });
    }
  });
  // Select a free vertical interval. All reads precede the final style write.
  const compact = matchMedia(
    gorenje
      ? "(max-width: 1100px), (max-height: 580px), (hover: none)"
      : "(max-width: 1119px), (max-height: 540px), (hover: none)",
  );
  root.toggleAttribute("data-sq-compact", compact.matches);
  function layout() {
    if (!root.offsetWidth || open) return;
    const box = root.getBoundingClientRect();
    // Keep the contacts centered when the separate desktop arrow appears.
    const extra =
      gorenje && !compact.matches && !up.hidden ? up.offsetHeight + 20 : 0;
    const height = box.height + extra;
    const oldLift = parseFloat(root.style.getPropertyValue("--sq-lift")) || 0;
    const base = box.bottom + oldLift + extra;
    let bottom = base;
    const zones = [];
    for (const el of document.querySelectorAll(avoid)) {
      if (root.contains(el)) continue;
      const r = el.getBoundingClientRect();
      if (
        !r.height ||
        !r.width ||
        r.right <= box.left - 5 ||
        r.left >= box.right + 5 ||
        r.top >= base + 5 ||
        r.bottom <= 0
      )
        continue;
      if (
        r.width > 200 &&
        r.height > 160 &&
        !el.hasAttribute("data-quick-avoid")
      )
        continue;
      zones.push(r);
    }
    for (const r of zones.sort((a, b) => b.top - a.top)) {
      if (r.bottom > bottom - height - 5 && r.top < bottom + 5)
        bottom = r.top - 5;
    }
    const lift = bottom - height >= 70 ? Math.ceil(base - bottom) : 0;
    root.style.setProperty("--sq-lift", lift + "px");
  }
  let timer;
  function fitOpenMenu() {
    if (!open) return;
    // Let shadows extend outside the list when all rows fit in the viewport.
    if (gorenje)
      list.toggleAttribute(
        "data-sq-scroll",
        list.scrollHeight > list.clientHeight + 3,
      );
    const lift = parseFloat(root.style.getPropertyValue("--sq-lift")) || 0;
    const previous =
      parseFloat(root.style.getPropertyValue("--sq-open-lift")) || 0;
    const upperEdge =
      document.querySelector("header")?.getBoundingClientRect().bottom || 0;
    const space =
      list.getBoundingClientRect().top + previous - Math.max(0, upperEdge);
    root.style.setProperty(
      "--sq-open-lift",
      Math.max(0, Math.floor(Math.min(space, lift))) + "px",
    );
  }
  function update() {
    up.hidden =
      topAfter === false ||
      window.scrollY <= (topAfter ?? window.innerHeight * 0.65);
    clearTimeout(timer);
    timer = setTimeout(() => (open ? fitOpenMenu() : layout()), 120);
  }
  on(window, "scroll", update);
  on(window, "resize", update);
  on(compact, "change", () => {
    root.toggleAttribute("data-sq-compact", compact.matches);
    expand(false);
    update();
  });
  const observer = new ResizeObserver(layout);
  document.body.append(root);
  observer.observe(document.querySelector("main") || document.body);
  observer.observe(root);
  update();
  layout();
  return () => {
    clearTimeout(timer);
    controller.abort();
    observer.disconnect();
    root.remove();
  };
}
