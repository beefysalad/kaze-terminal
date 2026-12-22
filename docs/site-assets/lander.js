// Copy buttons.
document.querySelectorAll('[data-copy]').forEach(button => {
  button.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(button.dataset.copy);
      button.textContent = 'Copied';
      document.getElementById('copy-status').textContent = 'Commands copied to clipboard.';
      setTimeout(() => { button.textContent = 'Copy'; }, 1800);
    } catch {
      button.textContent = 'Select text';
      document.getElementById('copy-status').textContent = 'Copy unavailable. Select and copy the commands below.';
    }
  });
});

// Windows visitors get the Windows download first.
if (/Windows/.test(navigator.userAgent)) {
  const mac = document.querySelector('[data-download="mac"]');
  const win = document.querySelector('[data-download="windows"]');
  mac.classList.replace('primary', 'secondary');
  win.classList.replace('secondary', 'primary');
  win.parentNode.insertBefore(win, mac);
}

// Screenshots: every window and "See ..." button opens the lightbox.
const shots = {
  sessions: 'Sessions marked needs you, running and done, an alert card, and the API server’s log in the panel under the terminal',
  agents: 'A subagent open in the panel under its session, reading like Claude’s own transcript',
  board: 'The agents board, opened with Cmd+Shift+A: what needs you first, then each session’s agents, with the selected one open beside them',
  palette: 'The palette, opened with Cmd+K: waiting sessions first, then everything else',
  workspaces: 'Workspaces settings: the Todo API card open, with its API, Web and Health members',
  settings: 'Appearance settings with ten themes and a live preview',
  about: 'About Kaze on macOS',
  'moment-needs': 'A card at the bottom right: dark-mode, Claude needs your permission to use Bash',
  'moment-servers': 'The API workspace member open as a tab in the panel under the session, showing its server log',
  workers: 'Reviewer, tests and docs workers nested under their Claude parent in todo-api, with tagged reports and the worker count',
  'workers-consent': 'Kaze asks whether to allow a Claude parent to start a Codex reviewer, with Allow and Deny controls',
  'workers-popover': 'The worker count opens a popover naming reviewer, tests and docs, with their states and Stop all workers',
  'workers-settings': 'Settings, Agents: Let agents start workers, the reviewer template and Worker instructions'
};
const order = Object.keys(shots);
const box = document.getElementById('lightbox');
const boxImg = document.getElementById('lightbox-img');
const boxCap = document.getElementById('lightbox-cap');
let current = 0, opener = null;
function show(i) {
  current = (i + order.length) % order.length;
  const key = order[current];
  boxImg.src = `site-assets/kaze-${key}.png`;
  boxImg.alt = shots[key];
  boxCap.textContent = shots[key];
}
function openShot(key, from) {
  opener = from;
  show(order.indexOf(key));
  clearTimeout(closeTimer);
  if (!box.open) box.showModal();
  if (reducedMotion.matches) box.classList.add('is-open');
  else requestAnimationFrame(() => requestAnimationFrame(() => box.classList.add('is-open')));
}
document.querySelectorAll('[data-open]').forEach(button => button.addEventListener('click', () => openShot(button.dataset.open, button)));
box.querySelectorAll('[data-step]').forEach(button => button.addEventListener('click', () => show(current + Number(button.dataset.step))));
let closeTimer;
function closeShot() {
  clearTimeout(closeTimer);
  box.classList.remove('is-open');
  if (reducedMotion.matches) box.close();
  else closeTimer = setTimeout(() => box.close(), 320);
}
box.querySelector('[data-close]').addEventListener('click', closeShot);
box.addEventListener('cancel', event => { event.preventDefault(); closeShot(); });
box.addEventListener('click', event => { if (event.target === box) closeShot(); });
box.addEventListener('keydown', event => {
  if (event.key === 'ArrowRight') show(current + 1);
  if (event.key === 'ArrowLeft') show(current - 1);
});
box.addEventListener('close', () => { if (opener) opener.focus(); });

// The moments: four real Kaze screenshots. Scrolling steps through them while the window is pinned;
// the list (or keys 1 to 4) jumps to one. Without pinning, the list just switches them.
const captions = {
  needs: 'Claude asked for permission in another session. The card names it the way the sidebar does; ⌘ J takes you there.',
  servers: 'Click a workspace member and its terminal opens as a tab in the panel under Claude. Click it to type; click Claude to take the keyboard back.',
  agents: 'A subagent’s own words lead, then its steps. It sits in the same panel as your servers.',
  done: 'Done cards show the start of Claude’s reply and how long it ran, then hide by themselves.'
};
const names = Object.keys(captions);
const cap = document.querySelector('[data-cap]');
const chips = [...document.querySelectorAll('[data-moment]')];
const layers = [...document.querySelectorAll('[data-shot-for]')];
let shown = -1;
function moment(i) {
  if (i === shown) return;
  shown = i;
  chips.forEach((c, n) => c.setAttribute('aria-pressed', String(n === i)));
  layers.forEach((img, n) => {
    img.classList.toggle('on', n <= i);
    if (n === i) img.removeAttribute('aria-hidden'); else img.setAttribute('aria-hidden', 'true');
  });
  cap.textContent = captions[names[i]];
}
const track = document.querySelector('[data-moments]');
const run = { top: 0, room: 1 };
function pickMoment(i) {
  if (Motion.pinned) scrollTo({ top: run.top + run.room * (i + .5) / names.length, behavior: 'smooth' });
  else moment(i);
}
chips.forEach((c, i) => c.addEventListener('click', () => pickMoment(i)));
document.addEventListener('keydown', event => {
  if (box.open || event.ctrlKey || event.metaKey || event.altKey) return;
  if (/^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement.tagName)) return;
  const r = track.getBoundingClientRect();
  if (r.top > innerHeight * .6 || r.bottom < innerHeight * .4) return; // only while the moments are on screen
  const i = Number(event.key) - 1;
  if (i >= 0 && i < chips.length) pickMoment(i);
});
moment(0);

// Sum release ZIP downloads, including the ZIPs used for app updates.
// Keep the figure hidden if GitHub is unavailable rather than showing a partial total.
(async () => {
  const fact = document.getElementById('download-fact');
  const count = document.getElementById('download-count');
  if (!fact || !count) return;
  try {
    let total = 0;
    for (let page = 1; ; page++) {
      const response = await fetch(`https://api.github.com/repos/beefysalad/kaze-terminal/releases?per_page=100&page=${page}`, { signal: AbortSignal.timeout(8000) });
      if (!response.ok) return;
      const releases = await response.json();
      for (const release of releases) for (const asset of release.assets || []) if (asset.name.endsWith('.zip')) total += asset.download_count;
      if (releases.length < 100) break;
    }
    if (total > 0) { count.textContent = total.toLocaleString('en-US'); fact.hidden = false; }
  } catch {
    // Downloads stay usable offline or after rate limiting.
  }
})();

// Hero: the second line turns through what Kaze knows. It rests when the hero is off screen or the
// tab is hidden, stops for good once a visitor picks a state, and never starts under reduced motion.
{
  const HOLD = 3400;
  const hero = document.querySelector('[data-hero]');
  const turn = hero.querySelector('[data-turn]');
  const states = [...hero.querySelectorAll('.hs')];
  const kinds = ['is-all', 'is-working', 'is-needs', 'is-done'];
  hero.style.setProperty('--hold', `${HOLD}ms`);
  // The heading's own label already says the full line, so the moving letters are decoration.
  const phrases = states.map((state, n) => {
    const phrase = document.createElement('span');
    phrase.className = `phrase ${kinds[n]}`;
    phrase.setAttribute('aria-hidden', 'true');
    let d = 0;
    state.dataset.line.split(' ').forEach((text, k) => {
      if (k) phrase.append(' ');
      const mask = document.createElement('span');
      mask.className = 'm';
      [...text].forEach(letter => {
        const i = document.createElement('i');
        i.textContent = letter;
        i.style.setProperty('--d', d++);
        mask.append(i);
      });
      phrase.append(mask);
    });
    return phrase;
  });
  phrases[0].classList.add('in');
  turn.replaceChildren(...phrases);
  let at = 0, held = false, inView = true, timer = 0;
  function rest() {
    clearTimeout(timer);
    states.forEach((state, n) => {
      state.classList.remove('run');
      state.classList.toggle('full', n === at && (held || reducedMotion.matches));
    });
  }
  function go(n) {
    if (n !== at) {
      phrases.forEach((p, k) => { p.classList.toggle('out', k === at); p.classList.toggle('in', k === n); });
      at = n;
      states.forEach((state, k) => state.setAttribute('aria-pressed', String(k === n)));
      hero.querySelectorAll('.lede b').forEach(word => word.classList.toggle('on', word.classList.contains(kinds[n])));
    }
    play();
  }
  function play() {
    rest();
    if (held || !inView || document.hidden || reducedMotion.matches) return;
    void states[at].offsetWidth; // let the bar empty before it fills again
    states[at].classList.add('run');
    timer = setTimeout(() => go((at + 1) % states.length), HOLD);
  }
  states.forEach((state, n) => state.addEventListener('click', () => { held = true; go(n); }));
  document.addEventListener('visibilitychange', play);
  reducedMotion.addEventListener('change', () => { if (reducedMotion.matches && !held) go(0); else play(); });
  new IntersectionObserver(entries => { inView = entries[entries.length - 1].isIntersecting; play(); }).observe(hero);
}

// The window: it rises from a tilt to full size, then the sidebar rows light up one at a time.
{
  const stage = document.querySelector('[data-stage]');
  const pin = stage.querySelector('.stage-pin');
  const win = stage.querySelector('.stage-window');
  const keys = [...stage.querySelectorAll('.stage-key li')];
  let top = 0, room = 1;
  const spot = i => {
    stage.dataset.spot = i;
    keys.forEach((k, n) => k.classList.toggle('on', n === i));
  };
  Motion.add({
    measure() { const b = Motion.box(stage); top = b.top; room = b.height - pin.offsetHeight; },
    draw(y) {
      // Phones have no pin, so the window settles as it nears the middle of the screen.
      const p = clamp((y + innerHeight - top) / (innerHeight * (Motion.pinned ? 1 : .75)));
      const e = 1 - (1 - p) ** 2;
      win.style.transform = p === 1 ? '' : `perspective(1600px) rotateX(${(1 - e) * 24}deg) scale(${.8 + e * .2})`;
      const q = Motion.pinned ? (y - top) / room : -1;
      spot(q < .06 || q >= .9 ? -1 : Math.min(2, Math.floor((q - .06) / .28)));
    },
    reset() { win.style.transform = ''; spot(-1); }
  });
}

// Moments: which quarter of the pinned stretch are we in?
Motion.add({
  measure() { run.top = Motion.box(track).top; run.room = Math.max(1, track.offsetHeight - innerHeight); },
  draw(y) {
    if (!Motion.pinned) return;
    const p = clamp((y - run.top) / run.room) * names.length;
    const i = Math.min(names.length - 1, Math.floor(p));
    moment(i);
    chips.forEach((c, n) => c.style.setProperty('--fill', clamp(p - n)));
  }
});

// Features: the section is as tall as its row is wide, so scrolling down slides the row sideways.
{
  const slide = document.querySelector('[data-slide]');
  const row = slide.querySelector('.slide-row');
  let top = 0, dist = 0;
  Motion.add({
    size() {
      dist = Motion.pinned ? Math.max(0, row.scrollWidth - document.documentElement.clientWidth) : 0;
      slide.style.height = Motion.pinned ? `${innerHeight + dist}px` : '';
    },
    measure() { top = Motion.box(slide).top; },
    draw(y) { row.style.transform = Motion.pinned ? `translate3d(${-clamp(y - top, 0, dist)}px,0,0)` : ''; },
    reset() { row.style.transform = ''; }
  });
  // Tabbing to a control in a panel that is off to the side brings that panel in.
  row.addEventListener('focusin', event => {
    if (!Motion.pinned || !event.target.matches(':focus-visible')) return;
    const panel = event.target.closest('.panel');
    if (panel) scrollTo({ top: top + clamp(panel.offsetLeft - 80, 0, dist), behavior: 'smooth' });
  });
}

// Workspaces and workers: the window drifts slower than the words and grows into place.
document.querySelectorAll('[data-drift]').forEach(plate => {
  const home = plate.closest('.ws');
  let mid = 0, reach = 1;
  Motion.add({
    measure() { const b = Motion.box(home); mid = b.top + b.height / 2; reach = (innerHeight + b.height) / 2; },
    draw(y) {
      const away = clamp((mid - y - innerHeight / 2) / reach, -1, 1);
      const travel = Motion.pinned ? 90 : 0;
      plate.style.transform = `translate3d(0,${away * travel}px,0) scale(${1 - Math.max(0, away) * .12})`;
    },
    reset() { plate.style.transform = ''; }
  });
});

// The performance statement lights up word by word as it crosses the screen.
{
  const line = document.querySelector('.statement > p');
  splitWords(line);
  const words = [...line.querySelectorAll('.w')];
  let top = 0, height = 1;
  Motion.add({
    measure() { const b = Motion.box(line); top = b.top; height = b.height; },
    draw(y) {
      const p = clamp((y + innerHeight * .85 - top) / (height + innerHeight * .35)) * (words.length + 3);
      words.forEach((w, i) => { w.style.opacity = .2 + .8 * clamp((p - i) / 3); });
    },
    reset() { words.forEach(w => { w.style.opacity = ''; }); }
  });
}

// The download panel opens out to the edges of the window.
{
  const panel = document.querySelector('[data-bleed]');
  let top = 0;
  Motion.add({
    measure() { top = Motion.box(panel).top; },
    draw(y) { panel.style.setProperty('--shut', (1 - clamp((y + innerHeight - top) / (innerHeight * .75))).toFixed(4)); },
    reset() { panel.style.setProperty('--shut', 0); }
  });
}

// The footer character settles as the page ends.
{
  const foot = document.querySelector('.k-foot');
  const kanji = foot.querySelector('.foot-kanji');
  let top = 0, height = 1;
  Motion.add({
    measure() { const b = Motion.box(foot); top = b.top; height = b.height; },
    draw(y) { kanji.style.transform = `translate3d(0,${(1 - clamp((y + innerHeight - top) / height)) * -45}%,0)`; },
    reset() { kanji.style.transform = ''; }
  });
}

Motion.start();
