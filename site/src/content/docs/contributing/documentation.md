---
title: Writing docs
description: Where the documentation lives, how to preview it, and the rules for writing pages.
---

The public docs are the pages in `site/src/content/docs/`. This page says where a doc belongs, how to preview the site and how to write a page.

## Where docs live

| Who needs it | Where |
| --- | --- |
| Users and contributors | `site/src/content/docs/`: `guide/` (using Sona), `contributing/` (working on Sona), `reference/` (add-ons, the CLI, theme files). It renders, and the build checks its links |
| Only agents and maintainers (architecture rationale, the threat model, CI, releases) | `docs/` in the repository, not published |

- Add a doc only where the next reader would otherwise guess wrong.
- A change that makes a doc wrong fixes or deletes it in the same pull request.
- Write no history: no "we tried X", dated captures, run logs or issue-number stories. A decision that still binds is stated as a rule; its reason lives in the pull request.
- Evidence (screenshots, measurements, run output) goes in the pull request, not the repository. Golden images under `testdata/` are the exception.
- Code comments cite a doc by heading: `docs/<file>.md, "Heading"`. Never cite a section number, and renaming a cited heading means fixing every cite.
- Aim for under 300 lines in a `docs/` page and under 150 in a site page.

## Preview the site

```sh
devenv shell -- docs
```

This installs the dependencies and starts the site on `http://localhost:4321`. Pages reload when you save.

## Check before you push

```sh
cd site
npm run lint
npm run build
```

`npm run lint` checks the markdown. `npm run build` fails on a broken internal link. The Pages workflow runs both on every pull request that touches `site/`.

## Writing rules

- Lead with what the reader wants to do. Use second person, active voice and short sentences.
- Give each page one title in title case, and sentence-case headings that name the task: "Install on Linux".
- Open with one or two sentences, then the steps. Use a numbered list for steps, bullets for options and a table for reference facts. Nest lists at most two levels.
- Prefer a code block or a table to a paragraph.
- Keep history, internal reasons and implementation detail out of user pages. Say what the reader can do; leave how it is built to `docs/`.
- Use an aside only for a real warning or tip.
- Reference pages open with a one-line `>` description. Each command or token is a heading, its arguments are a bullet list (`name` type (optional) - description), and platform-only items carry _Linux_, _macOS_ or _Windows_.

## The home page picture

The picture at the top of the home page and the README, `src/assets/hero-light.webp` and `hero-dark.webp`, is three real Sona windows, offset and layered with rounded corners and soft shadows on a transparent background, 2400 px wide and under 400 KB each. Each window is in a different theme and plays a song stopped about halfway, so the picture shows the design, the themes and playback together: an album page with its colour wash behind, an artist page in a community palette in the middle, Now Playing with time-synced lyrics in front. The light and the dark picture use different themes and different music, chosen to read on a light and on a dark page. The mini player pictures, `miniplayer-light.webp` and `miniplayer-dark.webp`, are the Mini player window on its own, 840×264. Make them again when the interface changes enough to date them.

The windows are signed in with a maintainer's account, so songs play in full with no Preview badge. Show only catalogue pages: no library page, no playlist, nothing already in the library (an album's button must read Add, not In library), and no other personal data.

1. Build the probe app: `devenv shell -- go build -tags probe,sqlite_fts5 -o /tmp/sona-probe ./cmd/sona`.
2. Start a private headless desktop with `devenv shell -- headless -- <script>` (`e2e/headless.sh`). In it, give the output scale 2 (`swaymsg 'output HEADLESS-1 mode --custom 3840x2400@60Hz scale 2'`) and start a silent sound server, so playback runs: `pulseaudio -n --daemonize=no --exit-idle-time=-1 --load="module-native-protocol-unix auth-anonymous=1" --load=module-null-sink`.
3. Start one window per screen with an empty profile: new `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME` and `XDG_CACHE_HOME` folders, the first holding `sona/settings.json` with the theme, the mode, the window size, the first-run setup done and Apple's playlists folded, for example `{"theme":"dark","themeId":"oled","window":{"width":1280,"height":800},"onboarding":{"completed":true},"sidebar":{"foldedSections":["apple-music"]}}`. Run `SONA_PRIVATE=1 SONA_DEV_INSTANCE=hero MYGO_AUTOMATION=<folder>/a.sock /tmp/sona-probe` with `DBUS_SESSION_BUS_ADDRESS` set to your own desktop's bus, so Sona reads the stored sign-in from your keyring, and your own `HOME`. Set the window's size with `swaymsg '[app_id="dev.coredev.Sona"] resize set 1280 800'`; each capture is then 2560×1600. Quit the app and delete the folders when the window is captured; new folders for the next window keep the player bar from remembering the last one.
4. Drive the window over the automation socket (`e2e/automation`: `Input`, `Act`, `Tree`, `Capture`; `cmd/uiprobe` shows a client): focus the search box, type the title, press Enter, open the result and press a song's Play button. Seek to about halfway with the Seek slider's `increment` action, reading the time beside it between steps. For Now Playing, open it from the player bar's cover and turn on Lyrics, so a lyric line is lit. Click an empty part of the title bar so no control keeps a focus ring, then capture once the artwork has loaded; `capture` with `{"window": <id>}` takes the Mini player, opened from the player bar. Light, dark and the community palettes are `themeId` values (`internal/ui/theme/themes`).
5. Cover what belongs to the account and the private session: paint the sidebar from under Playlists to above Settings (pinned and own playlists) in the sidebar's colour, and copy the player bar's empty background over the Private switch, which `SONA_PRIVATE=1` holds on. Take each rectangle from the window's tree (its `bounds`, doubled): `magick capture.png -fill "#<sidebar colour>" -draw "rectangle <x1>,<y1> <x2>,<y2>" \( +clone -crop <w>x<h>+<x>+<y> +repage \) -geometry +<x'>+<y'> -composite clean.png`.
6. The sidebar is the system's window material, which the capture holds at 70% opacity: flatten each window onto one neutral colour (`#2a2a30` for the dark picture, `#f3f3f6` for the light), scale it to 1400×875, round it and draw a 1.5 px hairline round it (white at 16% for the dark picture, black at 18% for the light) so its edge holds on a page of its own colour. With ImageMagick and libwebp (`nix shell nixpkgs#imagemagick nixpkgs#libwebp`), per window:

   ```sh
   magick clean.png -background "#2a2a30" -alpha remove -alpha off -filter Lanczos -resize 1400x875! \
     \( -size 1400x875 xc:none -fill white -draw "roundrectangle 0,0,1399,874,26,26" \) \
     -alpha off -compose CopyOpacity -composite -compose Over \
     -fill none -stroke "rgba(255,255,255,0.16)" -strokewidth 1.5 -draw "roundrectangle 0.75,0.75,1398.25,873.25,26,26" \
     -background none -gravity center -extent 1640x1115 \
     \( +clone -fill black -colorize 100 -channel A -blur 0x30 -evaluate multiply 0.55 +channel -roll +0+34 \) \
     +swap -compose Over -composite window.png
   ```

   Lay the three on a transparent 2400×1640 canvas with `-geometry`, the back window at +40+40, the middle at +480+340 and the front at +920+630 (each window's file is padded by 120 px for its shadow, so subtract that from the offsets), and write each with `cwebp -q 85 -alpha_q 90 -m 6 hero.png -o hero-dark.webp`. Write the Mini player captures as they are, with `cwebp -q 90 -m 6`.
7. Look at every picture on a page background of its own mode, then check the alt text in `index.mdx` and `README.md` still describes them.
