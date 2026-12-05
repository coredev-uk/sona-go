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

The picture at the top of the home page and the README, `src/assets/hero-light.webp` and `hero-dark.webp`, is three real Sona windows, offset and layered with rounded corners and soft shadows on a transparent background, 2400 px wide and under 400 KB each. Each window is in a different theme, so the picture shows the design and the themes together: an album page with its colour wash behind, an artist page in a community palette in the middle, Now Playing with time-synced lyrics in front. The light and the dark picture use different themes, chosen to read on a light and on a dark page. Make it again when the interface changes enough to date it. Use only catalogue content: no account, no personal data, and never your own library.

1. Build the probe app: `devenv shell -- go build -tags probe,sqlite_fts5 -o /tmp/sona-probe ./cmd/sona`.
2. Start one window per screen with an empty profile, so nothing of yours can show: a new `HOME` (macOS keeps Sona's settings under it, `internal/config/paths_darwin.go`) holding a `Library/Application Support/Sona/settings.json` with the theme, the mode, the window size and the first-run setup done, for example `{"theme":"dark","themeId":"solarized","window":{"width":1280,"height":800},"onboarding":{"completed":true}}`. Run `HOME=<that folder> SONA_PREVIEW=1 SONA_PRIVATE=1 SONA_DEV_INSTANCE=hero MYGO_AUTOMATION=/tmp/sona-hero.sock /tmp/sona-probe`, signed out. On a Retina display the scale is 2 and each capture is 2560×1600. Kill the app and delete the folder when the window is captured; a new folder for the next window keeps the player bar from remembering the last one.
3. Drive the window over the automation socket with a short Go program on `e2e/automation` (`Dial`, `PressRole`, `Input`, `Capture`; `cmd/uiprobe` shows the client): focus the search box, type the title, press Enter, open the result, press its Play button (the 30-second preview plays; a signed-out Sona has no other playback), and for Now Playing press the Lyrics toggle and wait for the label `Lyrics from Musixmatch`, so a lyric line is highlighted. Capture once the artwork has loaded. Light, dark and the community palettes are `themeId` values (`internal/ui/theme/themes`).
4. The sidebar is the system's window material, which the capture holds at 70% opacity: flatten each capture onto one neutral colour (`#2a2a30` for the dark picture, `#f3f3f6` for the light), scale it to 1400×875 and round it. With ImageMagick and libwebp (`nix shell nixpkgs#imagemagick nixpkgs#libwebp`), per window:

   ```sh
   magick capture.png -background "#2a2a30" -alpha remove -alpha off -filter Lanczos -resize 1400x875! \
     \( -size 1400x875 xc:none -fill white -draw "roundrectangle 0,0,1399,874,26,26" \) \
     -alpha off -compose CopyOpacity -composite \
     -background none -gravity center -extent 1640x1115 \
     \( +clone -fill black -colorize 100 -channel A -blur 0x30 -evaluate multiply 0.55 +channel -roll +0+34 \) \
     +swap -compose Over -composite window.png
   ```

   A 1.5 px hairline round each window (`-stroke` on a second `roundrectangle`, white at 16% for the dark picture, black at 18% for the light) keeps its edge on a page of its own colour. Lay the three on a transparent 2400×1640 canvas with `-geometry`, the back window at +40+40, the middle at +480+340 and the front at +920+630 (each window's file is padded by 120 px for its shadow, so subtract that from the offsets), and write each with `cwebp -q 85 -alpha_q 90 -m 6 hero.png -o hero-dark.webp`.
5. Look at both pictures on a page background of their own mode, then check the alt text in `index.mdx` and `README.md` still describes them.
