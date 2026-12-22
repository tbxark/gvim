# Keybindings

gvim ships five keymaps: `default`, `macos`, `macos-gui`, `emacs` and `vscode`. The platform
picks the first (`macos` on macOS, `default` elsewhere); `--keymap NAME` or `"keymap"` in the
config chooses another, and *Select Keybinding Map* (or View > Keybinding Style) switches for the
current session. To keep a switch, set `"keymap"` in the config.

## The presets are Fresh's

The five files hold Fresh's own bindings for the contexts gvim resolves: `global`, `normal`,
the file explorer (`file_explorer`, which Fresh spells `fileExplorer`), the terminal dock, and the
overlay contexts `prompt`, `searchPrompt`, `popup`, `menu`, `settings` and `dock` (see "How overlay
keys work"). They inherit the way Fresh's do: `default` is the base, `macos`, `emacs` and `vscode`
inherit it, and `macos-gui` inherits `macos`. A preset holds every binding of its ancestors
plus its own, so a key Fresh defines once is defined for every preset.

| Preset | Own bindings | In effect |
|---|---|---|
| `default` | 269 | 266 |
| `macos` | 61 | 289 |
| `macos-gui` | 52 | 340 |
| `emacs` | 98 | 331 |
| `vscode` | 11 | 273 |

"Own bindings" is the preset's file; "in effect" is its own and inherited bindings after
overrides, one per context and chord. Fresh's `completion` and `compositeBuffer` contexts are not
emitted: gvim's completion popup and its compare view are not keymap surfaces (the popup's
keys are handled in code), so a user binding there is skipped with a warning.

The command palette keeps Fresh's command usage history (most recent first, 50 commands) and
uses it to rank equal matches and the empty `>` query, with never-used commands alphabetical.
Its `:` quick-open mode takes an absolute line (`120` or `120:5`) or a signed relative jump
(`+3`, `-2`), as Fresh's goto-line provider does; the row names the relative target and Enter
clamps it into the document.

The editor's `Ctrl+L` (`expand_line_selection`) grows the selection to whole lines: with no
selection it takes the caret line including its newline, repeated presses walk one line further,
and an upward selection squares off over the lines it already covers. With multiple carets every
caret's line selection grows together, as Fresh's action does; a visual block keeps its
primary-caret behavior. So the coverage is Fresh's: file, edit, selection (block selection too), the word, line, page and
document moves, multi-cursor (next match, above and below, line ends), marks and bookmark slots
0 to 9, macros, search and replace (including Query Replace and find-in-selection), the language
server (completion, hover, definition, references, implementation, rename, code actions), shell
commands, case transforms, folding and the view, tabs and splits, the explorer, the terminal
dock, the sidebar section cycle, code tours and compare files. The overlay contexts carry
Fresh's rows for the keys gvim's surfaces already understand: the prompt field's moves, page keys for
its suggestion list, select-all (Ctrl+A paints the real reverse-video selection; a left click places
the caret at the clicked rune, while Fresh's prompt has no drag/double-click word selection; the macOS and Emacs
presets keep their own Ctrl+A prompt move-start binding), move-selecting (Shift+Left/Right/Home/End and
Ctrl+Shift+Left/Right select by word), word deletion, paste, and
copy/cut of the selected range (or the whole prompt when nothing is selected; copy/cut report only
after a native clipboard write confirms them, and a cut keeps the
prompt on failure or when only OSC 52 is available, where both report requested rather than Copied;
a late result is dropped unless it belongs to the same active prompt, workspace generation and latest
copy/cut operation; copy/cut are single-flight, use only the native writer when one exists, and a
process-wide permission refuses another workspace's write while one is pending rather than queueing it;
a canceled not-yet-started write is skipped, but a started writer has no cancel and keeps the
permission until it returns); the find bar's match steps and option toggles
(`Alt+C`/`Alt+W`/`Alt+R`/`Alt+I`); list navigation and cancel;
the menu bar's walk and close; the settings page's close, activate, reset, slash search and question-mark
key help; and the dock's focus keys. Each preset keeps its own idiom:
Emacs has the `C-x` chords and the `M-` keys, VS Code has `Ctrl+K Ctrl+L` and friends, macOS
keeps its Ctrl and Option keys, `macos-gui` uses Cmd (a terminal that reports Super sends those;
the Ctrl keys it inherits still work when it does not), and `default` is the cross-platform set.

A few keys are gvim's, where Fresh has none: `F7` (chrome focus cycle; `F6` is Fresh's
own global Remote Indicator binding and stays a normal, rebindable keymap row),
`Ctrl+Shift+P` (Command Palette), `Ctrl+Shift+S`
(Save As), `Ctrl+Shift+K` (Delete Line), `Ctrl+Shift+D` (Duplicate Line), `Alt+Z` (Toggle Fold),
`Ctrl+\` and `Alt+\` (Split Right and Split Below), `Alt+Shift+W` (Close Split), macOS
`Alt+Shift+S` (Save As), `macos-gui` `Cmd+Shift+D` (Duplicate Line) and `Cmd+Shift+F` (Live
Grep), Emacs `C-x C-n` (New File) and `C-x f` (Toggle Fold), and the VS Code preset's
`Ctrl+Shift+F` (Live Grep), `Ctrl+Shift+E` (Focus Explorer), `Ctrl+K Ctrl+L` (Toggle Fold),
`` Ctrl+` `` (Toggle Terminal) and `Ctrl+Shift+\` (Matching Bracket). Fresh leaves Duplicate
Line, Fold and most Save As keys to the palette; gvim keeps a key for them.

One terminal key belongs to the dock, not the keymap: Ctrl+Space toggles the terminal dock between
the live shell and its read-only scrollback, and Ctrl+] gives the keyboard back to the editor
(Shift+PageUp also enters scrollback). The dock reads Ctrl+Space before the keymap, so no preset
binds it.

Shortcut labels (menus, palette, welcome screen, status row, help, tour) come from the active
keymap and are written one way: `Ctrl+S`, `Ctrl+Shift+P`, `Alt+Left`, `Ctrl+X Ctrl+S` for a
sequence. A command with no key in the active keymap shows none. The help lists only keys that
run their action, so a key a preset gives to another action (Emacs's `Ctrl+R` is Find Previous) is
not listed as the old action's key.

## Menu accelerators

The menu bar has Fresh's accelerators: `F10` opens the bar, and `Alt+F`, `Alt+E`, `Alt+V`,
`Alt+S`, `Alt+G`, `Alt+H` and `Alt+X` open the File, Edit, View, Selection, Go, Help and
Explorer menus. gvim's LSP menu, which Fresh does not have, is on `Alt+L`. Underlines and the
Alt chords follow the `editor.menu_bar_mnemonics` setting (on by default): with it on the bar
underlines each menu's Alt+letter and the chords open the menus; with it off the underlines and
the Alt+letter chords go, and F10 stays. A binding in the editor can shadow an accelerator, as
Fresh's own keymaps do, because the normal context wins: `Alt+L` is To Lower Case in the editor,
macOS and Emacs move a word on `Alt+F`, and Emacs's `Alt+G` starts its Go to Line chord. The
underline still shows; the key runs the context action. While the bar is hidden the accelerators
say so instead of opening a dropdown.

## Search and replace

The find bar (`Ctrl+F`), Find and Replace (`Ctrl+R`) and Query Replace (`Ctrl+Alt+R`) work on one
buffer. Fresh's `Alt+A` opens the
**project-wide Search and Replace** panel, which searches the project's files and the open buffers'
unsaved text and replaces across files. Opening the panel with a non-empty single-line selection
shorter than 200 UTF-8 bytes pre-fills its search field with that text. The panel's keys are answered by the panel itself, as every
overlay's are: `Tab` moves between the search field, the replacement field, the file-glob field and
the result rows (Git Grep has no replacement row: its `Tab` walks search, files and rows);
`Alt+A` cycles the scope chip through all files, open buffers and the current file (Open Buffers
searches only the open buffers' unsaved text; the file-glob field narrows the All Files walk);
`Alt+C`/`Alt+R`/`Alt+W`/`Alt+I` toggle Case, Regex, Whole and Confirm Each; `Alt+P` toggles soft wrap in the
preview column (a long line continues on the next display row instead of being cut, and
the session remembers the setting for the next panel); the file-glob field takes comma or
space separated patterns (`*.go`, `src/**`, `*.{go,md}`); Up and Down in the search field walk the
session's earlier patterns. In the match tree,
`Space` checks or unchecks the focused row (a file row takes all its matches), `a` checks every
match, `n` unchecks every match, and `Enter` on a match opens it. While the result rows have
the focus the selected match's context shows in a syntax-coloured preview column at the right
of the results (it hides in a narrow window): `PgUp`/`PgDn` page the preview, `Ctrl+Home`/
`Ctrl+End` jump it to the file's start/end, and the wheel over the column scrolls it three lines
(`Home`/`End` still move the row selection). `Alt+Enter` replaces every
checked match and `Shift+Enter` replaces the focused row alone (its checked matches for a file
row), each after a confirmation; the changed files stay as unsaved tabs ("N files changed in M tabs;
Save All to write"). `Alt+Q` lists the result set as a filterable list whose `Enter` jumps to a
match (gvim's quickfix export; the palette's *Project Search Results in List* row runs the same
command), and `Ctrl+Alt+Right`/`Ctrl+Alt+Left` step through the last project search's matches from
the editor. The command palette's *Git Grep* row runs `git grep` in the work tree and shows the
same result list read-only, with `Alt+C` for case sensitivity and a Files field whose
patterns are git pathspecs (validated like the project globs, brace groups expanded into one pathspec per branch, then passed to git). Live Grep still searches the
project's files only and cannot replace.

## Changing a key

*Edit > Keybinding Editor...* (or *Open Keybinding Editor* in the palette) lists the active bindings
with their key, action id, description, context and source, as Fresh's editor does.

- `Up`, `Down`, `PgUp`, `PgDn`, `Home`, `End` move.
- `/` searches the text of a row. `r` searches by key: press a key and only the rows that hold exactly
  that key stay. `Tab` switches between the two searches, `Esc` clears them.
- `c` cycles the context filter (all, global, normal, file_explorer, terminal), `s` the source
  filter (all, custom, keymap). The header shows the filters that are on.
- `Enter` edits the highlighted row: press the new key (press `Enter` on the key field first to record
  `Esc`, `Tab` or `Enter` themselves), `Tab` to the action (type to get suggestions) and the context,
  then `Enter` on the context or `Ctrl+S` to apply. `a` adds a binding. The dialog warns when the key
  is already bound.
- `d` resets a custom binding to the keymap's or unbinds a keymap one, `x` disables a key with a
  `noop` entry.

The footer names only the keys above, and always `Ctrl+S save`, even in a narrow terminal. The dialog
opens inside the table, one cell in from its border.

Changes stay **pending**: the table shows them at once, but nothing is written and no key changes
until you press `Ctrl+S` in the table, which writes the `keybindings` list of the user config file and
makes it live. Closing with pending changes asks *Save* (`S`), *Discard* (`D`) or *Cancel* (`Esc` or
`C`). Like Fresh's editor, the dialog cannot record a key sequence; sequences are listed and can be
reset, unbound or disabled, and are written by hand. On a terminal too small for the dialog the editor
says so and does not open it.

The list is Fresh's documented form, so it can also be written by hand. A file that holds the object
form, `"keybindings": {"bindings": [...]}`, keeps that form when the editor saves; a file without
bindings gets the list:

```json
{
  "keybindings": [
    { "key": "k", "modifiers": ["ctrl"], "action": "save", "when": "normal" },
    { "key": "s", "modifiers": ["ctrl"], "action": "unbind", "when": "normal" },
    { "keys": [{ "key": "x", "modifiers": ["ctrl"] }, { "key": "l" }], "action": "goto_line" }
  ]
}
```

`when` defaults to `normal`. Your bindings win over the keymap's, and a key you rebind replaces the
keymap's binding, as in Fresh (the editor's dialog does warn about a key already in use). An `unbind`
entry removes the binding and, in an overlay context (`prompt`, `searchPrompt`, `popup`, `menu`,
`settings`, `dock`), also suppresses the overlay's built-in fallback: the key does nothing there
instead of falling back to the built-in operation the user meant to disable. That is tested for the
overlay router; two keymap limits remain documented residuals: multi-key bindings are not consulted in
overlay contexts (the overlay router handles one press at a time; the pending-chord state lives in the
root for the normal context), and the `completion`, `compositeBuffer` and text-field contexts are
outside the router (Fresh's own editors implement them per surface). Show Warnings
lists each keymap binding that one of your entries replaces, and the status row does not, because a
deliberate rebinding would show a problem on every start. `unbind` removes a keymap binding, `noop`
disables a key. A single key you bind frees the sequences that start with it.

Key and modifier names are Fresh's (docs/configuration/keyboard.md): `esc`, `pgup`, `pgdn`, `ret`,
`bs`, `del`, `ins`, `spc`, the punctuation names such as `plus`, `minus` and `bracketleft`, the keypad
names `kp_*`, `f1` to `f35`, and names are not case-sensitive. The modifiers are `ctrl` (or
`control`), `alt`, `shift` and `super` (or `cmd`, `command`, `meta`).

`"active_keybinding_map"`, Fresh's name for the keymap setting, is read as `"keymap"` (`keymap` wins if
both are set). Fresh's custom keymap files (`keybinding_maps`) are not supported: a non-empty one
produces a warning, so list the keys under `keybindings` instead.

## Prefix keys

A key that starts a multi-key binding in the active keymap is a prefix, as in Fresh. Emacs's
`Ctrl+X` and `Alt+G` and VS Code's `Ctrl+K` start chords: the first press is held, the status row
shows it (`Ctrl+X-`), and the next key completes the binding. A key that completes no binding is
dropped and the status row says so (`Ctrl+X Z is not bound`); it never edits the text. `Esc`
cancels. The held key waits without a timeout. A single key you bind yourself frees the sequences
that start with it. This is not the plugin prefix rule, which has a one-second timeout.

## How overlay keys work

The editor, the file explorer and the terminal dock resolve their keys through the keymap as
before. The overlays that take their keys in code consult the keymap too, in the Fresh context
of the surface on top: the prompt (`prompt`), the find bar (`searchPrompt`), the palette, a picker and the
file browser (`popup`), the menu bar's dropdown and the context menu (`menu`), the Settings page
(`settings`), and the dock (`dock`). The top overlay looks the key up before its own handler:
a bound action runs the surface's operation (or, for a real model action, the same dispatch a
preset or plugin binding runs), and an unbound key falls through to the built-in handler exactly
as before. The file browser's built-in keys include `Alt+.` hidden entries, `Alt+E` encoding
auto-detection (off opens an encoding list before the file), and `Alt+S` sort order. Rebind a cancel action and the surface's default chord still falls through to the same
operation; `Esc`, `Enter`, the arrows and the page keys therefore keep their meanings.

Limits, all deliberate: only single-key bindings apply in the overlay contexts (a sequence there
is skipped with a warning, since the router resolves one key at a time); `unbind` removes the
preset's row, but the surface's built-in handler still runs on the freed chord; a prompt's selection
is the single-line field's rune range (a left click places the caret, but there is no mouse drag/double
or multi-line selection); copy/cut use that selected range, or the whole prompt when nothing is selected; the Settings page has type-to-filter, slash search and question-mark key help; the completion and compositeBuffer contexts, the custom settings/theme dialogs and the plugin panels
are not keymap surfaces yet (a binding there is skipped with a warning, as are bindings in
contexts Fresh does not name).

## Differences from Fresh

- Live Grep's overlay keys are handled by the palette's built-in overlay, not this keymap file. Fresh binds both `Alt+Q` and `Alt+M` to `live_grep_export_quickfix`; gvim accepts both and opens the same quickfix-style list. `Alt+D` toggles the Diagnostics scope when the LSP store has published diagnostics, matching Fresh's `live_grep_toggle_diagnostics`.
- Remote workspaces are implemented over the SSH workspace authority (`docs/authority.md`). Fresh's global `F6` now opens the Remote Indicator menu from whatever chrome region or editor has the keyboard: a local session reports `Workspace: Local` and that this session has no remote authority; a remote session reports `Workspace: Remote` with the SSH authority (`user@host`), its connected/reconnecting/disconnected state and reason, the remote workspace root, and the `Reconnect SSH` action (the existing authority reconnect, run in a command, not on the update goroutine). `F6` is Fresh's global `show_remote_indicator_menu` keymap binding (part of the default preset, so a keybinding override can move it to another chord or context like any action); the gvim chrome focus cycle that used to live on `F6` is now on `F7`, a built-in root key handled before the keymap. The action resolves with exact context precedence before plugin panels and the terminal (a focused dock checks its Dock binding, then Terminal, then Global, so a user Terminal F6 rebind or unbind is not shadowed by the global default; other focus paths check Normal then Global), and overlays/menu consult their own exact context and unbind tombstone before the global fallback (prompt, search prompt, popup, settings and menu included), so a modal F6 unbind cannot be bypassed while ordinary modal text input still flows to the field. An exact-context unbind is a tombstone only where the chord would otherwise fall through to the remote action or where it is a non-text control key the overlay handles (Esc/Enter and the like): F6/a moved remote chord in that focus is consumed instead of reaching the weaker global binding, while an unbound printable character still flows to the modal text field/typeahead, editor or terminal (the same rule applies to a keymap adapter that reports only a legacy unbind tombstone, with no exact resolver).
- The project-wide Search and Replace panel applies replacements to tabs and leaves them unsaved
  (Fresh writes hidden buffers to disk); the notice asks for Save All. It includes match-tree
  checkboxes, scoped replace, a file-glob field and streaming results (see `docs/ui.md`).
- Fresh's macOS `Ctrl+T` and `macos-gui` `Cmd+Shift+O` open a Go to Symbol mode. gvim's palette has
  no symbol mode, so those bindings open the command palette and ignore the recorded `filter` argument.
- The gvim-only keys are the ones listed above under "The presets are Fresh's".
- `macos-gui` binds Cmd chords, which a terminal only sends with a keyboard protocol that reports
  Super; without it the preset still has the Ctrl keys it inherits from `macos`.

## Mistakes are warnings

An unknown action, an unknown key or modifier, a `when` that gvim does not resolve, or a misspelt field
skips that one entry and shows a warning (the status row shows the first with the count, and *Show
Warnings* lists them all, with the config file's own problems). gvim still starts and the key keeps its
meaning. The skipped entry is not listed in the editor, but it stays in the file when the editor saves,
so fixing it is up to you. A `keymap` name that does not exist falls back to the platform
keymap and lists the valid names. `gvim config show` prints the same warnings on stderr.

Only the user config sets `keymap` and `keybindings`. A project's `.gvim/config.json` that names
either is ignored with a warning, so a repository cannot rebind your keys.

## Legacy terminal input edges

Terminals do not agree on how they encode a few keys. gvim normalizes the
differences Fresh's `normalize_key` normalizes, where the decoder preserves the
information:

* **Shift and CapsLock.** A legacy terminal may deliver an uppercase letter with no
  Shift modifier (Shift folded into the character, or CapsLock on; kitty-protocol
  terminals send the real Shift). An uppercase letter infers Shift unless CONTROL is
  set, so `Shift+P` matches both encodings while CapsLock+Ctrl+A still fires
  `Ctrl+A`. The CapsLock/NumLock/ScrollLock lock bits are keyboard state, not chord
  modifiers, and are ignored: `Ctrl+Shift+P` is the palette on a terminal with
  CapsLock on. A *named* key keeps only the reported Shift, as before.
* **AltGr.** Windows reports AltGr as Ctrl+Alt. A Ctrl+Alt chord with one printable
  rune is text input (Fresh's text-input-modifier rule), so international layouts can
  type `@ [ ] { }`; an action bound to the chord still wins, and a multi-rune or
  non-printable text is not passed through. On terminals that send AltGr as a plain
  printable character (most Unix terminals) no normalization is needed.
* **Key release.** No legacy terminal reports a key release, and gvim does not enable
  the kitty keyboard protocol's event-reporting flags: it neither fakes kitty support
  nor changes the key encoding for terminal fallback. The Windows console backend
  reports releases, and plugins can subscribe to the `key_release` event on such a
  backend (docs/plugins/events.md); on a legacy terminal that subscription is simply
  silent. There is no fallback that turns a release into a press or vice versa.
* **Focus reporting** stays where it was: terminal focus reporting is requested only
  while a remote authority needs reconnect-on-activate. The plugin
  `chrome_focus_changed` event is about the editor's own regions, not terminal
  window focus.
