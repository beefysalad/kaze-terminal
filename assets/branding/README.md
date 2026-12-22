# Kaze branding

The logo is the Kaze bird, flying level, with a rounded "kaze" wordmark. SVGs are
flat paths with outlined lettering: no gradients, fonts or embedded bitmaps.

Three files are the source. Edit these, then run the export below:

- `kaze-mark.svg`: the bird, in a 64 by 64 box.
- `kaze-mark-16.svg`: the same bird tuned for 20 px and under, with a larger eye
  and heavier tail tips. The app embeds it for the title bar on 1x screens.
- `kaze-wordmark.svg`: the lettering and the "by Patrick" byline.

The export writes the rest:

- `kaze-logo.svg` and `kaze-logo-light.svg`: README/full logo with attribution.
- `kaze-lockup.svg` and `kaze-lockup-light.svg`: compact logo without attribution.
  The app embeds the dark SVG, reads the `mark` and `word` groups once, and draws
  its own attribution and theme colors.
- `kaze-icon.svg`: full tile for Windows and the website favicon.
- `kaze-app-icon-macos.svg`: icon artwork with macOS canvas margins.
- `windows/kaze-icon-<px>.png` and `kaze.icns`: platform icons.

The bird is `#aa99ff` on dark, `#6651bd` on light and `#bcacff` on the `#19172a`
icon tile. Keep the first two in step with `internal/ui/settings_about.go`.

The app's reader (`internal/ui/lockup.go`) takes absolute M, L, H, V, C, Q and Z
commands only, so no arcs. It fills by winding: holes (the eye, the inside of the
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
