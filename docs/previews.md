# Previews

Choose **Previews** in the sidebar or **Browse previews** in the command palette.
The default shortcut is `g p` (`g v` remains an alias); the viewer shows your effective shortcut, including
personal overrides. `leader v` remains Voice typing.

The library shows saved images and documents with searchable titles and paths.
A wide window fits four large covers at normal scale. Use **Compact** for a
denser grid. Filters count sets, so a mixed set can appear under both Images
and Documents. The document filter reads Markdown when all documents are Markdown.
Document tiles show excerpts from the saved snapshots. Hover over a cover for
the original paths or use **Info** in the viewer.
**Reset filters** clears the query and type filter and returns focus to search.
The library initially shows up to 24 sets; **Show more previews** extends it.
Search matches titles and the source paths stored with each item.
Source folders provide context; they are not inferred project or session labels.
The original local preview snapshots remain available after restarting Hivemind.
There is no automatic purge: saved sets remain until manually removed from
Hivemind's preview data directory.

Choose a saved set to open its content in a dedicated viewer. A single document
file opens as a reader; a single image opens in an image viewer. Multiple items
can be browsed as a grid, with **Previous item**, **All items** and **Next item**
inside the viewer. The saved-set library does not share the reading area.
**Library** returns to the library and focuses the selected set, keeping
the search query. Hivemind remembers the selected item, grid/detail mode, optional
thumbnail strip, each document’s scroll/text size and each image’s zoom/center.
These positions belong to immutable saved item names inside their set and survive
reopening or restarting. Images and accompanying Markdown reports stay together. Missing or unreadable
content reports an error; Back keeps the library available.

A new publication does not replace the set being read or reset its position.
**View new set** explicitly opens the incoming publication. Switching sets keeps
fullscreen active. Fullscreen fills the window, including tall and ultrawide
displays; document content scrolls inside the reader. Close restores focus to the control that opened the library.

## Keyboard navigation

Press **?** for shortcuts that apply to the current view, including your configured
keys. In a small window use **More** to reach secondary controls. Typing in a
search field edits the query. Escape closes search before leaving the reader.

| Where | Keys | Action |
| --- | --- | --- |
| Library | / | Focus search |
| Library and grid | Arrows, Home, End, Enter | Move with the grid, jump to an end or open the selection |
| Viewer | F, M | Toggle fullscreen or hide the toolbars on a single image or document |
| Item | Left / Right or H / L | Previous or next item |
| Item | I, Y, O | File details, copy original path, open source folder |
| Image | + / −, 0, 1 | Zoom, fit or use one CSS pixel per image pixel |
| Image | W, Z | Fit the width or switch between fit and actual size |
| Image | Shift + arrows | Pan the enlarged image |
| Image set | T, C | Toggle thumbnails or choose an image to compare |
| Comparison | A, B, S, V | Focus either pane, link or unlink pan and zoom, toggle the before/after slider |
| Document | / or Ctrl/Cmd F | Find literal text |
| Search | Enter, Shift Enter | Next or previous result |
| Document | n, Shift N | Continue to the next or previous match outside the search field |
| Document | J/K, Up/Down, Page Up/Down, Ctrl D/U | Scroll, move a page or move half a page |
| Document | Home or g g, End or Shift G | Go to the beginning or end |
| Document | + / −, 0 | Increase, decrease or reset text size |
| Markdown | T | Show or hide the heading outline |
| Plain text and code | #, Shift + Left/Right | Toggle line numbers or scroll horizontally |
| Active review | P | Toggle the focused image |
| Viewer | Q, Esc | Close or finish explicitly with Q. Use Esc to back up one level without submitting. |

Double-click an image to zoom around the pointer. Drag to pan. Fit follows
the window size. The **Thumbnails** strip also supports arrows and Enter.
**Copy path** and **Open folder** use the original location. Saved snapshots
stay readable if a file moves. Neither action recreates a missing original.

### Remapping

Use the existing `[keys]` section of Hivemind's config.toml. For example, the
following bindings switch fit width to X, use a sequence for file details and
disable the open-folder shortcut.

```toml
[keys]
"preview.width" = "x"
"preview.info" = "u i"
"preview.folder" = ""
```

The new commands use the `preview.` prefix. They apply inside Previews.
The image inspector in a terminal also uses the image sizing, first/last
and shortcut help bindings.

| Group | Command suffixes |
| --- | --- |
| Common | help, find, panel, first, last, copy, folder, info, focus |
| Images | width, zoomToggle, compare, paneA, paneB, sync, wipe |
| Documents | textLarger, textSmaller, textReset, nextMatch, prevMatch, halfDown, halfUp, lines |

## Reading documents

Publish a report with related files using
`hive preview report.md app.log config.yaml changes.diff main.go`.
Documents are limited to 1 MiB each. The reader supports Markdown, plain text,
logs, JSON, YAML, TOML, diffs and common source files. The
[extension list](../internal/preview/source.go) includes supported filenames
such as Dockerfile and Makefile. All documents, including Markdown, must use
UTF-8 without NUL bytes. Source and plain text display literally. Source highlighting covers up to
256 KiB or 12,000 tokens. The rest remains visible and searchable.

**Contents** shows a collapsible heading outline, capped at 200 headings.
The desktop toolbar includes an estimated reading time.
**Find in document**, or Ctrl/Cmd F while the reader has focus, searches literal
text without interpreting it as markup or a regular expression. Enter / Shift
Enter and Previous / Next move through results; Escape closes search before
leaving the reader. Search highlights up to 500 matches and reports when capped.
The reading-size controls range from 80% to 160%; the percentage button resets
to 100%. Text remains selectable, links retain their normal behavior, and only
the document scrolls inside its reading surface. These tools do not change the
stored snapshot.

## Comparing images

From an image in a set containing at least two images, choose **Compare**,
select a second image from that set, then **Open comparison**. This is an explicit
mode, not a permanent split in normal viewing. Each image has its own controls.
Linked pan and zoom use image-relative centers; **Unlink pan & zoom** lets you
inspect each independently. Keyboard zoom/pan acts on the last focused pane.
Use **Before / after** to align both images on one canvas. Drag the divider
or focus it and use Left/Right. Press **V** to return to side-by-side viewing.
The toolbar names the active pane, A or B, and its heading border marks it visually.
**P** toggles the focused image only during an active picking review. Pick A / B
buttons provide the same action. Escape or **Exit comparison** returns to the
single-image viewer without completing a review. Narrow windows stack the panes
in a scrollable area instead of squeezing both horizontally.

## Image reviews

Include at least one image when using `--pick`. You can include documents
for context. Use `hive preview --pick --wait` to wait for the result.
**Pick image** or **P** toggles the current image. **Finish review** or **Q**
finishes that review after queued picks are saved, allowing its waiting CLI to
return the selected paths. Back and Escape return to the library without
finishing the review. Closing the library also leaves that review unfinished.

If a selection fails to save, the review stays open. Pick the affected image
again to retry, or reopen the review to check the last saved choices. A
finished review keeps the result returned to the CLI, even if another
window still has it open.

Opening a set from history is read-only: it shows saved picks, but does not
change them or signal review completion. Unfinished pick requests remain
available as **Resume review** actions, including after an app restart. Resume
the intended review to change its picks and explicitly finish it. Browsing or
closing another historical set leaves that request unfinished.

## Testing

The controller tests compile the actual Svelte state module with synthetic RPCs;
they exercise incoming publication races, persisted positions, pending picks
and historical browsing, including review-safe Back navigation. The browser
fixture verifies fullscreen geometry at 1600×1000, 2560×1440 and 3840×1600,
separate image/document viewing, optional thumbnails, linked/unlinked comparison,
image/reader position after restart, file-action errors, and a 600-pixel layout
at 160% text scale. It renders the production components
with synthetic images/documents and isolated browser storage. Preview storage
and CLI tests use temporary directories. This validation does not contact live
agents or the user's installed Hivemind process.
