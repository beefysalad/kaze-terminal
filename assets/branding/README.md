# Kaze branding

The logo is "Cut", a folded K in three flat shades of lilac, with a "kaze" wordmark cut at
the same angle. SVGs are flat paths with outlined lettering: no gradients, fonts or embedded bitmaps.

Three files are the source. Edit these, then run the export below:

- `kaze-mark.svg`: the K, in a 64 by 64 box, as three groups: `mid` (the whole outline), then
  `lo` (the folds) and `hi` (the upper arm) on top. Shapes overlap, so no gap shows between them.
- `kaze-mark-16.svg`: the same K tuned for 20 px and under, with a deeper fold
  and a darker shadow. The app embeds it for marks that small.
- `kaze-wordmark.svg`: the lettering and the "by Patrick" byline.

The export writes the rest:

- `kaze-logo.svg` and `kaze-logo-light.svg`: README/full logo with attribution.
- `kaze-lockup.svg` and `kaze-lockup-light.svg`: compact logo without attribution.
  The app embeds the dark SVG, reads the `mark` and `word` groups once, and draws
  its own attribution and theme colors.
- `kaze-icon.svg`: full tile for Windows and the website favicon.
- `kaze-app-icon-macos.svg`: icon artwork with macOS canvas margins.
- `windows/kaze-icon-<px>.png` and `kaze.icns`: platform icons.

Shades, dark to light: `#8065cf`, `#b8a5f6`, `#eee8ff` on dark and on the `#19172a` icon tile;
`#3c236f`, `#7854bd`, `#a48ae1` on light. Keep both in step with `internal/ui/settings_about.go`.
The title bar has no logo, only the name (the owner's call, 2026-12-24).

The app's reader (`internal/ui/lockup.go`) takes absolute M, L, H, V, C, Q and Z
commands only, so no arcs. It fills by winding: holes (the inside of the
a and e) must run the opposite way to the outer shape.

To regenerate the logo SVGs, Windows PNGs, macOS ICNS and website copies:

```sh
npm ci --prefix tools/branding
npm run --prefix tools/branding export
```

Then regenerate the Windows executable resources from `cmd/kaze`:

```sh
go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out rsrc --arch amd64,arm64
```

`go test ./assets/branding ./internal/ui` checks platform exports and what
Gio actually draws. Do not change resource version metadata
for an artwork update; version bumps belong to the release workflow.
