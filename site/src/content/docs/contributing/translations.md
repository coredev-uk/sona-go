---
title: Translations
description: Write strings for translation, map them to Apple's wording and keep the catalogues in step.
---

Every string the interface shows goes through `i18n.T`. The English text is the message's identity, and the catalogues are generated from the code.

## Add or change a string

1. Write the string where it is shown:

   ```go
   i18n.T("Add to library")
   i18n.T("{count, plural, one {# song} other {# songs}}", "count", n)
   i18n.TC("keyboard key", "Home") // context: the same word, another meaning
   ```

2. Regenerate the catalogue from the repository root:

   ```sh
   devenv shell -- go run ./cmd/i18ntool extract          # writes en.po and en-XA.po
   devenv shell -- go run ./cmd/i18ntool extract -check   # fails, with the changes, when they are stale
   ```

3. Commit the changed `.po` files. They are generated: never edit them by hand.

Rules:

- The message and its context must be string literals (or literals joined with `+`). A variable or `fmt.Sprintf` result can't reach the catalogue, and `extract` rejects it.
- Put the whole sentence in one message, with `{name}` arguments and ICU plurals. Never build a sentence from pieces: translators can't reorder words they never see together.
- Changing an English message's wording makes it a new message and drops its Apple mapping and its translations.
- A message no call asks for is dropped from the catalogue.

`extract` reads every `i18n.T` and `i18n.TC` call under `internal/ui`, except test files and `testdata`, and writes `internal/ui/i18n/locales/en.po` and `en-XA.po` whole, with the Go files that ask (`#: internal/ui/features/…/page.go`) and the translators' notes. `check` and `go test ./cmd/i18ntool` run `extract -check`. It also fails when `apple-keys.json` maps a message the UI no longer asks for: remove its entry, or bring the message back.

## Wording and case

Titles are in Title Case, Apple's style; everything else is in sentence case.

| Where | Case | Example |
| --- | --- | --- |
| Page and section headings, nav items, dialog titles, tab, settings group and column names | Title Case | "Made for You", "Songs in Your Library" |
| Buttons, menu items, body text, hints and errors | Sentence case | "Add to library" |

The same words in a title and in a button are two messages. A message and its siblings use one verb: when a button says "Delete from library", its confirmation, toast and failure message say "delete" too.

## Add a note for translators

A comment starting with `translators:` directly above the call (or ending on the line the call ends on) becomes a `#.` note in the catalogue:

```go
// translators: Equaliser preset
return i18n.T("Flat")

// translators: {0} is the number of songs.
// translators: Said by screen readers when a song starts.
label := i18n.T("{0, plural, one {# song} other {# songs}}", 0, n)
```

- Each line starting with `translators:` is one note; the lines after it, up to the next marker, continue it. Other comments are not notes.
- Say what the message means where the text doesn't: a preset, a name or environment variable to keep as is, who reads it (screen readers) and what each argument is.
- A message asked for in several places gets the notes of all of them, sorted.

## Check the pseudo-locale

`en-XA` shows each message accented, longer and in brackets (`[Ĥöɱé one]`). `go test ./internal/ui/app` builds the main pages in it and fails when a message appears in plain English, which finds text that skipped `i18n.T`, is cut or is built from pieces.

## Use Apple's wording

Sona adopts Apple Music's own translations for every message that means the same as one of Apple's web strings. Check Apple's wording (its en-GB strings, keys like `ASE.Web.Music.*`) **before** writing new copy, and use it where the meaning matches.

Two files in `internal/ui/i18n/locales/` hold the mapping:

- `apple-keys.json` maps messages (English msgid and context) to Apple's string keys, with placeholder renames.
- `apple-keys-rejected.json` lists reviewed matches that do not hold in Sona's context, with the reason.

Neither holds Apple's text, and Apple's text is never committed or bundled. The app fetches Apple's bundles from music.apple.com at run time and caches them (`internal/i18n/applestrings`, cache `$XDG_CACHE_HOME/sona/strings`), and `cmd/i18ntool` fetches them on every run. `go test ./internal/i18n/applestrings` fails when the mapping no longer fits `en.po`: remove the entry, or bring the message back, then re-run `match`.

### Propose and apply matches

After `extract`:

```sh
go run ./cmd/i18ntool match     # counts; proposals for unmapped messages
```

The proposals land in `internal/ui/i18n/locales/apple/proposals.json` (gitignored), with Apple's en-GB text next to each message. Review each in context (`#:` in `en.po` says where the message is shown):

- Set `"decision"` to `"accept"`, or to `"reject"` with a `"reason"`.
- Change `"key"` to one of `"alternatives"` when another of Apple's keys fits better.

Then apply:

```sh
go run ./cmd/i18ntool match -apply internal/ui/i18n/locales/apple/proposals.json
```

This copies only the message, key and placeholders into the mapping (or the pair into the rejected list) and checks them against `en.po`. `match` also fails when a mapped key has gone from Apple's en-GB bundle.

`match` ignores case, curly quotes, ellipses and closing punctuation: Apple's "Add to Library" maps to Sona's "Add to library", and a title-case Apple string is no reason to reject a match for a title.

| | When |
| --- | --- |
| **Adopt Apple's wording** (in the case of the place it is shown) | Apple's string names the same action, concept or state in the same kind of UI place, even when the words differ: the verb or the articles, "Back" for "Go back", "Delete from library" for "Remove from library", no closing ellipsis on a dialog opener. |
| **Keep Sona's wording and record the refusal** in `apple-keys-rejected.json` with its reason | The meaning differs (a keyboard key against a page name, browser navigation against skipping a track); Apple's text is styled for another place (upper-case badges); Apple's text drops something Sona's says; the placeholders can't map (Apple's "1 Playlist" fixes the count in its singular form). |

### Import Apple's locales

```sh
go run ./cmd/i18ntool import    # what the app would get, every locale
```

`import` finds each locale's bundle from music.apple.com's current index script and runs the app's conversion and checks: `@@name@@` placeholders become Sona's `{name}`, Apple's `.one`, `.other` and similar keys become ICU plurals, and a message whose placeholders disagree with Sona's is refused. It writes gitignored `internal/ui/i18n/locales/apple/<locale>.po` files for review (each entry tagged `#. apple-key: …`), prints a per-locale summary and each refusal's reason, and fails when a mapped key has gone from en-GB. The app never reads these files.

A locale is selectable once it covers 90% of Sona's messages (`selectableShare` in `internal/ui/i18n`). To see Apple's strings in the app below that, lower the value in a local build only.

## Go's own text

Text Go shows itself, outside the UI packages, lives in Go's catalogue, `internal/i18n/l10n`, never in the UI's:

- the tray menu and the mini player's title;
- desktop notification buttons, file chooser titles and filters, and the sleep inhibitor's reason;
- the command line's help, manual page, completions, output and errors.

Services never send text to the UI: they send codes the UI words (`internal/services/errors.go`).

Mark a message by its type, `l10n.Message`, and show it through the user's `*l10n.Printer`. Get the printer from `Deps.Language.Printer()` in services, `Options.Language` in the app shell and `Env.Printer` in the command line:

```go
const msgQuit l10n.Message = "Quit Sona" // a translator note

label := p.T(msgQuit)
line := p.Sprintf(msgSearchNone, term) // msgSearchNone = "no results for %q"
```

- A message is a typed constant or variable, a conversion `l10n.Message("…")`, or the values of a `map[K]l10n.Message` or `[]l10n.Message` literal. Its value must be a string literal (or literals joined with `+`), or the name of another message. The declaration's comment becomes the translator's note.
- Messages are `fmt` formats. A translation keeps the English verbs and may reorder them (`%[2]s`); the app ignores a translation whose verbs differ. Extraction flags such messages `go-format`.
- Text that is the same in every language stays a plain string: command and option names, usage lines, file names, protocol strings, logs and the diagnostics bundle.

After adding or changing a message:

```sh
go run ./cmd/i18ntool extract          # writes internal/i18n/l10n/locales/en.po
go run ./cmd/i18ntool extract -check   # fails, with the changes, when it is stale
```

`en.po` is generated: sorted, with the files each message comes from and an empty `msgstr`. `go test ./internal/i18n/l10n/extract` and `check` fail when it is out of date. A translation is `internal/i18n/l10n/locales/<tag>.po`: the same msgids with `msgstr` filled in (fuzzy entries are skipped), embedded in the binary and picked for the Language setting, else the system's languages.
