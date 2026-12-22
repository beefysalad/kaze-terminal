// Shared by the lander and the changelog. Scrolling stays native: this only eases the drawing toward
// the real scroll position, and stops asking for frames once it catches up.
const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)');
const roomy = matchMedia('(min-width: 981px) and (min-height: 680px)');
const clamp = (n, lo = 0, hi = 1) => Math.min(hi, Math.max(lo, n));

const Motion = (() => {
  const root = document.documentElement;
  // Each scene may have size() (sets its own height), measure(), draw(y, page) and reset().
  const scenes = [];
  let y = scrollY, frame = 0, last = 0;
  // Where a box sits on the page, ignoring transforms on the box itself (pass an untransformed parent).
  const box = el => {
    const r = el.getBoundingClientRect();
    return { top: r.top + scrollY, height: r.height, width: r.width };
  };
  function tick(now) {
    const dt = Math.min(64, now - last || 16);
    last = now;
    const gap = scrollY - y;
    y = Math.abs(gap) < .4 ? scrollY : y + gap * (1 - Math.exp(-dt / 80));
    scenes.forEach(s => s.draw(y));
    frame = y === scrollY ? 0 : requestAnimationFrame(tick);
  }
  function wake() {
    if (frame || reducedMotion.matches) return;
    last = performance.now();
    frame = requestAnimationFrame(tick);
  }
  function layout() {
    const moving = !reducedMotion.matches;
    root.classList.toggle('motion', moving);
    root.classList.toggle('pin', moving && roomy.matches);
    scenes.forEach(s => s.size?.());
    if (!moving) { scenes.forEach(s => s.reset?.()); return; }
    scenes.forEach(s => s.measure?.());
    scenes.forEach(s => s.draw(y));
  }
  addEventListener('scroll', wake, { passive: true });
  addEventListener('resize', layout);
  reducedMotion.addEventListener('change', layout);
  roomy.addEventListener('change', layout);
  return {
    box, layout,
    get pinned() { return root.classList.contains('pin'); },
    add(scene) { scenes.push(scene); },
    start() { layout(); new ResizeObserver(layout).observe(document.body); }
  };
})();

// Reading progress. Kept for reduced motion too: it reports position, it doesn't decorate.
const bar = document.querySelector('.progress span');
function updateProgress() {
  const room = document.documentElement.scrollHeight - innerHeight;
  bar.style.transform = `scaleX(${room > 0 ? clamp(scrollY / room) : 0})`;
}

// Headings marked for it rise word by word from behind their own baseline.
function splitWords(node, state = { i: 0 }) {
  [...node.childNodes].forEach(child => {
    if (child.nodeType === 1) return splitWords(child, state);
    if (child.nodeType !== 3) return;
    const parts = document.createDocumentFragment();
    child.data.split(/([ \n]+)/).forEach(text => {
      if (!text.trim()) { if (text) parts.append(' '); return; }
      const mask = document.createElement('span');
      const word = document.createElement('span');
      mask.className = 'w';
      word.textContent = text;
      word.style.setProperty('--i', state.i++);
      mask.append(word);
      parts.append(mask);
    });
    child.replaceWith(parts);
  });
}

// One-time entrances. Without an observer, or with reduced motion, nothing is ever hidden.
if ('IntersectionObserver' in window && !reducedMotion.matches) {
  const seen = new IntersectionObserver(entries => entries.forEach(entry => {
    if (!entry.isIntersecting) return;
    entry.target.classList.add('is-visible');
    seen.unobserve(entry.target);
  }), { rootMargin: '0px 0px -10% 0px' });
  document.querySelectorAll('.moments h2, #hooks-title, #features-title, .duo h2, .get h2').forEach(h => {
    splitWords(h);
    h.classList.add('split');
    seen.observe(h);
  });
  const relay = document.querySelector('.relay');
  if (relay) { relay.classList.add('draws'); seen.observe(relay); }
  document.querySelectorAll('.k-head > p, .side > .k-head, #first-launch > .k-head, .ws-steps > li, .workers-note, .k-faq > details, .releases > .release, .guide-card, .steps > li, .archive-intro').forEach(row => {
    const place = [...row.parentElement.children].indexOf(row);
    row.style.setProperty('--reveal-delay', `${row.matches('li:not(.release)') ? Math.min(place, 6) * 70 : 0}ms`);
    row.classList.add('reveal');
    seen.observe(row);
  });
}
reducedMotion.addEventListener('change', () => {
  if (reducedMotion.matches) document.querySelectorAll('.reveal, .split, .draws').forEach(el => el.classList.add('is-visible'));
});

// Header: one underline follows the current section (or marks the current page).
const header = document.querySelector('.site-header');
const nav = document.querySelector('.nav');
const navLinks = [...nav.querySelectorAll('a')].map(link => ({ link, target: link.getAttribute('href')[0] === '#' ? document.querySelector(link.hash) : null }));
const page = nav.querySelector('[aria-current="page"]');
const indicator = document.createElement('span');
indicator.className = 'nav-indicator';
indicator.setAttribute('aria-hidden', 'true');
nav.append(indicator);
function updateHeader() {
  header.classList.toggle('is-scrolled', scrollY > 8);
  let active = page;
  if (!page) navLinks.forEach(({ link, target }) => {
    const r = target.getBoundingClientRect();
    if (r.top <= innerHeight * .4 && r.bottom > 84) active = link;
  });
  navLinks.forEach(({ link }) => {
    if (page) return;
    if (link === active) link.setAttribute('aria-current', 'location'); else link.removeAttribute('aria-current');
  });
  if (active && nav.getClientRects().length) {
    indicator.style.transform = `translateX(${active.offsetLeft}px) scaleX(${active.offsetWidth})`;
    indicator.style.opacity = '1';
  } else indicator.style.opacity = '0';
}
let headerFrame = 0;
function scheduleHeader() {
  headerFrame ||= requestAnimationFrame(() => { headerFrame = 0; updateHeader(); updateProgress(); });
}
addEventListener('scroll', scheduleHeader, { passive: true });
addEventListener('resize', scheduleHeader);
document.fonts.ready.then(scheduleHeader);
scheduleHeader();
