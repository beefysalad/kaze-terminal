// Build every logo file from three sources in assets/branding: kaze-mark.svg,
// kaze-mark-16.svg (the same bird tuned for 20 px and under) and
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
const mark = group('kaze-mark.svg', 'mark');
const small = group('kaze-mark-16.svg', 'mark');
const word = group('kaze-wordmark.svg', 'word');
const byline = group('kaze-wordmark.svg', 'byline');
const svg = (viewBox, label, body) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${viewBox}" role="img" aria-label="${label}">${body}</svg>\n`;
const g = (id, fill, transform, body) =>
  `<g id="${id}" fill="${fill}" fill-rule="evenodd" transform="${transform}">${body}</g>`;

// Logos. The app reads the mark and word groups of kaze-lockup.svg.
const themes = {
  '': { mark: '#aa99ff', word: '#f6f1e7', byline: '#bdb8ce' },
  '-light': { mark: '#6651bd', word: '#111216', byline: '#514d60' },
};
for (const [suffix, c] of Object.entries(themes)) {
  const lockup = g('mark', c.mark, 'translate(0 2)', mark) + g('word', c.word, 'translate(77 8)', word);
  write(`kaze-lockup${suffix}.svg`, svg('0 0 230 64', 'Kaze', lockup));
  write(`kaze-logo${suffix}.svg`, svg('-10 -8 250 96', 'Kaze by Patrick',
    lockup + g('byline', c.byline, 'translate(78 74)', byline)));
}

// Icons. macOS wants a margin around the tile; Windows and the favicon don't.
const icon = (x, size, rx, transform, body) => svg('0 0 1024 1024', 'Kaze',
  `<rect x="${x}" y="${x}" width="${size}" height="${size}" rx="${rx}" fill="#19172a"/>` + g('mark', '#bcacff', transform, body));
const win = icon(0, 1024, 226, 'translate(109 109) scale(13)', mark);
const winSmall = icon(0, 1024, 226, 'translate(150 102) scale(13)', small);
const mac = icon(100, 824, 184, 'translate(186.5 186.5) scale(10.5)', mark);
const macSmall = icon(100, 824, 184, 'translate(211 187) scale(10.5)', small);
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
