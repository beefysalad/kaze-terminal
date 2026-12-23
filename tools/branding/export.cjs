// Build every logo file from three sources in assets/branding: kaze-mark.svg,
// kaze-mark-16.svg (the same K tuned for 20 px and under) and
// kaze-wordmark.svg (the lettering). No font dependency.
const fs = require('node:fs');
const path = require('node:path');
const { Resvg } = require('@resvg/resvg-js');
const root = path.resolve(__dirname, '../..');
const branding = path.join(root, 'assets/branding');
const write = (name, data) => fs.writeFileSync(path.join(branding, name), data);
const group = (file, id) => {
  const m = fs.readFileSync(path.join(branding, file), 'utf8').match(new RegExp(`<g id="${id}"[^>]*>(.*?)</g>`, 's'));
  if (!m) throw new Error(`${file} has no "${id}" group`);
  return m[1];
};
// The mark is three groups, one per shade, painted in this order.
const shades = ['mid', 'lo', 'hi'];
const readMark = (file) => {
  const s = fs.readFileSync(path.join(branding, file), 'utf8');
  return Object.fromEntries(shades.map((id) => {
    const m = s.match(new RegExp(`<g id="${id}" fill="(#[0-9a-f]{6})">(.*?)</g>`, 's'));
    if (!m) throw new Error(`${file} has no "${id}" shade`);
    return [id, { fill: m[1], body: m[2] }];
  }));
};
const mark = readMark('kaze-mark.svg');
const small = readMark('kaze-mark-16.svg');
const word = group('kaze-wordmark.svg', 'word');
const byline = group('kaze-wordmark.svg', 'byline');
const svg = (viewBox, label, body) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${viewBox}" role="img" aria-label="${label}">${body}</svg>\n`;
const g = (id, fill, transform, body) =>
  `<g id="${id}" fill="${fill}" transform="${transform}">${body}</g>`;
// The mark in its own shades, or in fills that replace them.
const k = (m, transform, fills = {}) => `<g id="mark" transform="${transform}">` +
  shades.map((id) => `<g id="${id}" fill="${fills[id] || m[id].fill}">${m[id].body}</g>`).join('') + '</g>';

// Logos. The app reads the mark and word groups of kaze-lockup.svg.
const themes = {
  '': { mark: {}, word: '#f6f1e7', byline: '#bdb8ce' },
  '-light': { mark: { lo: '#3c236f', mid: '#7854bd', hi: '#a48ae1' }, word: '#111216', byline: '#514d60' },
};
for (const [suffix, c] of Object.entries(themes)) {
  const lockup = k(mark, 'translate(0 0)', c.mark) + g('word', c.word, 'translate(81 0)', word);
  write(`kaze-lockup${suffix}.svg`, svg('0 0 241 64', 'Kaze', lockup));
  write(`kaze-logo${suffix}.svg`, svg('-10 -8 261 98', 'Kaze by Patrick',
    lockup + g('byline', c.byline, 'translate(81 79)', byline)));
}

// Icons. macOS wants a margin around the tile; Windows and the favicon don't.
const icon = (x, size, rx, transform, m) => svg('0 0 1024 1024', 'Kaze',
  `<rect x="${x}" y="${x}" width="${size}" height="${size}" rx="${rx}" fill="#19172a"/>` + k(m, transform));
const win = icon(0, 1024, 226, 'translate(83 96) scale(13)', mark);
const winSmall = icon(0, 1024, 226, 'translate(48 48) scale(14.5)', small);
const mac = icon(100, 824, 184, 'translate(165.5 176) scale(10.5)', mark);
const macSmall = icon(100, 824, 184, 'translate(144 144) scale(11.5)', small);
write('kaze-icon.svg', win);
write('kaze-app-icon-macos.svg', mac);

const render = (source, width) => new Resvg(source, { fitTo: { mode: 'width', value: width } }).render().asPng();
fs.mkdirSync(path.join(branding, 'windows'), { recursive: true });
for (const px of [16, 20, 24, 32, 48, 64, 256]) {
  write(`windows/kaze-icon-${px}.png`, render(px <= 20 ? winSmall : win, px));
}
const entries = { icp4:16, icp5:32, icp6:64, ic07:128, ic08:256, ic09:512, ic10:1024,
  ic11:32, ic12:64, ic13:256, ic14:512 };
const chunks = Object.entries(entries).map(([type, width]) => {
  const data = render(width <= 20 ? macSmall : mac, width);
  const header = Buffer.alloc(8);
  header.write(type); header.writeUInt32BE(data.length + 8, 4);
  return Buffer.concat([header, data]);
});
const header = Buffer.alloc(8);
header.write('icns'); header.writeUInt32BE(8 + chunks.reduce((n, c) => n + c.length, 0), 4);
write('kaze.icns', Buffer.concat([header, ...chunks]));

for (const file of ['kaze-icon.svg', 'kaze-lockup.svg']) {
  fs.copyFileSync(path.join(branding, file), path.join(root, 'docs/site-assets', file));
}
console.log('Exported logo SVGs, Windows PNGs, macOS ICNS and website copies.');
