# @frostyard/lodge-ui

The look that frostyard's apps share: the design tokens as CSS custom
properties, the Tailwind v4 theme over them, the base layer, and the React
primitives the apps use
([ui-package.md](../docs/specs/ui-package.md)). Its rationale is
[ADR-0018](../docs/adr/0018-a-ui-package-beside-the-client.md).

Version 0.1.0 carries frostmail's values unchanged, so that an app that
moves to it looks the same. A change to a value is a look change, and ships
as a release of its own. [CHANGELOG.md](CHANGELOG.md) lists every version.

It is ESM source with no build step, and each app's bundler compiles it. The
CSS and `./theme` need neither React nor an icon set; `./react` needs both.

## The package moved to `@frostyard/frostui`

0.7.1 is the last release of `@frostyard/lodge-ui` under that name, and a
pointer release: the UI is 0.7.0's, unchanged, and only the package's name
and source move. From 0.8.0 the package is `@frostyard/frostui`, in
frostui's `suite/web` subdirectory, released as the suite tags
`suite/vX.Y.Z`. `suite/v0.8.0` is the **first** version under the new name;
its contract is
[the suite web spec](https://github.com/frostyard/frostui/blob/main/docs/specs/suite-web.md),
and the page to follow for current imports and subpaths is
[the suite web README](https://github.com/frostyard/frostui/blob/main/suite/web/README.md).
The examples below use the FrostUI name.

## How an app takes it

Pin it to a suite release, a frostui tag `suite/vX.Y.Z`, as a pnpm git
dependency. The dependency lives in frostui's `suite/web` subdirectory:

```json
"@frostyard/frostui": "github:frostyard/frostui#suite/vX.Y.Z&path:suite/web"
```

Take the newest `suite/v*` tag, `suite/v0.8.0` or later. Its name is the
first line of
`git ls-remote --tags --refs --sort=-v:refname https://github.com/frostyard/frostui 'refs/tags/suite/v*'`,
or GitHub > frostyard/frostui > Tags. An older tag can lack what this page
describes: [CHANGELOG.md](CHANGELOG.md) says what each version added.

**Before the move,** the package was `@frostyard/lodge-ui`, released here as
the lodge tags `ui/vX.Y.Z`. Those tags stay and keep installing the old
name, the last of them `ui/v0.7.1`:

```json
"@frostyard/lodge-ui": "github:frostyard/lodge#ui/v0.7.1&path:ui"
```

Between releases an app may pin a pushed frostui commit instead
(`#<commit>&path:suite/web`). The shell pins the package from frostui too,
as it pins `client/` from this checkout.

**The dependencies React, lucide-react and react-dom are optional peers**,
so an app that takes only the CSS or `./theme` installs none of them. The
`Menu` and the `Prompt` need react-dom: they portal onto the body (so does a
`Sheet` that takes `portal`).

### CSS

Import the files in this order, after Tailwind's own layers:

```css
@import "tailwindcss"; /* or Tailwind's layers one by one, as frostnotes does */
@import "@frostyard/frostui/tokens.css";
@import "@frostyard/frostui/accents.css"; /* optional: flags, quotes, avatars */
@import "@frostyard/frostui/theme.css";
@import "@frostyard/frostui/base.css"; /* optional: the page's base layer */
@import "@frostyard/frostui/fonts.css"; /* optional: Inter, bundled */
```

- `tokens.css` is the colours, light and dark, and the density tokens
  (`--control-h`, `--row-h`, `--pad-x`, larger under a coarse pointer). Each
  text token reaches 4.5:1 on every surface
  ([ADR-0021](../docs/adr/0021-the-text-tokens-reach-4-5-to-1-on-every-surface.md));
  `test/contrast.test.ts` checks it.
- `accents.css` is the domain tokens: `--flag-1` to `--flag-7`, `--quote-1`
  to `--quote-3`, `--avatar-0` to `--avatar-7`. An app that does not use
  them does not import the file.
- `theme.css` maps the tokens and the shared type roles to Tailwind
  utilities: `bg-window`, `text-secondary`, `border-separator`,
  `text-sidebar-row`, `text-reader-body`, `shadow-popover`, and the
  `narrow:` variant at `max-width: 599px`.
- `base.css` fills the page, sets 13px on 18px Inter, a focus ring, and no
  text selection.
- `fonts.css` imports `@fontsource-variable/inter`, which this package
  depends on, so the app needs no font dependency of its own.

**An app adds this line to its Tailwind entry**, because Tailwind v4 does
not scan `node_modules`:

```css
@source "../node_modules/@frostyard/frostui/src";
```

Without it, a utility that only the package's components use (`size-7`,
`bg-backdrop`) is missing from the app's CSS.

### React

```tsx
import { IconButton, Sheet, Splitter, cx, useNarrow } from "@frostyard/frostui/react";
// Also: Menu, Prompt, highlight, WindowControls, windowPlatform.
```

`Menu` is a menu at a point, or a narrow window's sheet; its rows are an
item with an icon, a check mark, keys and a disabled state, a separator, or
a submenu:

```tsx
<Menu
  label="Message"
  x={x}
  y={y}
  onSelect={(id) => run(id)}
  onClose={close}
  items={[
    { kind: "item", id: "open", label: "Open", keys: "Ctrl + O" },
    { kind: "item", id: "unread", label: "Mark as Unread", checked: unread },
    { kind: "separator" },
    { kind: "submenu", label: "Move to", items: [{ kind: "item", id: "inbox", label: "Inbox" }] },
  ]}
/>
```

A row is named by its label alone: the keys at its right are drawn for the
eye, and `aria-keyshortcuts` carries them in ARIA's form
(`Control+Shift+K`) when every part has a name there.

`IconButton` takes a label, the keys it answers to, and a lucide icon.
`Splitter` is a focusable separator that drags and moves 16px per arrow key.
`Sheet` is a modal frame: an overlay over `--backdrop`, `role="dialog"`,
Escape, and focus moved in and given back. Its defaults are a 480px frame,
a close button, an overlay that closes it and focus on the frame; an app
can change any of them:

```tsx
<Sheet
  title="Time"
  width={360}                       // a number of pixels, or a CSS length
  className="rounded-[10px]"        // classes for the frame
  titleClassName="text-[13px] font-semibold"
  showClose={false}
  closeOnOverlay={false}            // a form: only Escape or its buttons close it
  initialFocus="first"              // the first field, else the first control
  onClose={close}
>
  <input aria-label="Date" />
</Sheet>
```

A sheet that draws no heading takes `ariaLabel` instead of `title` (the type
requires one of the two); `role="alertdialog"` is for a confirmation; and
`portal` renders the sheet onto `document.body`, for a frame drawn inside a
scroll or overflow container. A portal needs react-dom, an optional peer.

```tsx
<IconButton label="Search" keys="Ctrl + F" icon={Search} onClick={openSearch} />
<Sheet title="Add a feed" description="The feed's address." onClose={close}>
  <input aria-label="Feed address" />
</Sheet>
```

`WindowControls` is the window's three buttons for an app that draws its own
title bar on the desktop. `onWindow` takes the apps' own commands, so an
app's handler can be passed as it is; `platform` is `"linux"` (the apps'
`IconButton`s, the default) or `"windows"` (flat caption buttons, 46px wide,
Close red on hover), and `windowPlatform()` reads it from the navigator:

```tsx
<WindowControls
  maximized={maximized}
  platform={windowPlatform()}
  onWindow={(command) => run(command)} // { kind: "minimize" | "toggleMaximize" | "close" }
/>
```

`Prompt` is the frame of a quick switcher, a command palette or a chooser:
a focused query field, a list that the arrows and the pointer choose from,
and a footer of keys. The app keeps its own commands, data and ranking, and
draws a row with `renderItem` (`highlight` marks the matched text):

```tsx
<Prompt<Note>
  label="Quick switcher"
  placeholder="Find or create a note…"
  query={query}
  onQuery={setQuery}
  items={results}
  itemKey={(note) => note.id}
  renderItem={(note) => <span>{highlight(note.title, note.ranges)}</span>}
  onEnter={(note, mods) => open(note, mods.ctrl)} // note is undefined for an empty list
  onClose={close}
  instructions={[
    { keys: "↵", text: "to open" },
    { keys: "esc", text: "to dismiss" },
  ]}
  emptyText="No notes found."
/>
```

### The scheme and the narrow window

`@frostyard/frostui/theme` is framework-free, so the shell and Porter use
it too:

```ts
import { applyScheme, followLodge, isNarrow, onNarrowChange } from "@frostyard/frostui/theme";

const stop = followLodge(lodge); // the shell's scheme, and every change of it
applyScheme(document.documentElement, null); // back to the system's scheme
```

## Rules

1. **The CSS custom properties are the contract.** Their names are
   frostmail's, and the Tailwind utilities are the same names the apps
   already use.
2. **No preflight, and no import of `tailwindcss`.** The app owns its
   preflight (frostnotes ADR-0025), and this package never imports
   Tailwind. `test/rules.test.ts` checks it.
3. **No React in the CSS or in `./theme`.** The shell and Porter are
   vanilla TypeScript, and `test/rules.test.ts` checks it.
4. **A token change is a release.** Before 1.0, a value change is a minor
   and says so in the changelog; a new token is a minor; a removed or
   renamed token is a major.
5. **The accent is frostyard's cold blue**
   ([ADR-0019](../docs/adr/0019-the-accent-is-frostyards-cold-blue.md)):
   `#2c6380` in the light and `#47b8ef` in the dark, with
   `--accent-contrast` and `--focus-ring` moving with it. A change of an
   accent value is a minor release before 1.0 and says so in the changelog.
6. **No runtime dependency but the font.** React, lucide-react and
   react-dom are optional peers.
7. **Every app bundles its own copy.** lodge serves each app's web build
   from disk, and no daemon serves a shared stylesheet
   ([ADR-0007](../docs/adr/0007-lodge-serves-every-apps-web-build-from-disk.md)).

## Building and testing

Only in the nsl machine (`make ui-check`; [dev/nsl/provision.sh](../dev/nsl/provision.sh)),
never on the host:

```sh
nsl run -m lodge sh -lc 'cd ui && pnpm install && pnpm run check'
```

`pnpm run check` is Biome, the type check and the tests. `make ui-fmt`
formats.
