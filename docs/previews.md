# Previews

Choose **Previews** in the sidebar or **Browse previews** in the command palette.
The default shortcut is `g p` (`g v` remains an alias); the viewer shows your effective shortcut, including
personal overrides. `leader v` remains Voice typing.

The library lists saved image and Markdown sets by title, creation time, item
count and type, with thumbnail covers and All / Images / Markdown filters.
Filter counts refer to sets, so a mixed set appears in both Images and Markdown.
Markdown covers and item tiles show a cached excerpt from the saved snapshot;
image tiles preserve the whole image. Source paths are limited to two lines in
the gallery, with the full path available on hover and in the item viewer.
**Reset filters** clears the query and type filter and returns focus to search.
The library initially shows up to 24 sets; **Show more previews** extends it.
Search matches titles and the source paths stored with each item.
Source folders provide context; they are not inferred project or session labels.
The original local preview snapshots remain available after restarting Hivemind.
There is no automatic purge: saved sets remain until manually removed from
Hivemind's preview data directory.

Choose a saved set to open its content in a dedicated viewer. A single Markdown
file opens as a reader; a single image opens in an image viewer. Multiple items
can be browsed as a grid, with **Previous item**, **All items** and **Next item**
inside the viewer. The saved-set library does not share the reading area.
**Back to previews** returns to the library and focuses the selected set, keeping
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

In the library, type into **Find a preview**, then use Up/Down to focus a result
and Enter to open it. Typing `q`, `f`, `p`, `h`, `j`, `k` or `l` in search edits
the query; it does not control the viewer.

With focus in the item viewer, arrows move between images or grid tiles, Enter
opens a tile, and Escape returns from detail to a multi-item grid, then to the
library. A single item returns directly to the library. Escape in the library
closes it. **F** toggles
fullscreen. Images support **+ / −** to zoom, **0** to fit, and **1** for actual
size (one image pixel per CSS pixel). Drag an enlarged image, or use **Shift +
arrows**, to pan; unmodified Left/Right still changes items. Toolbar buttons offer
the same zoom actions and show the current percentage and image dimensions.
An image starts fitted until you change its view; reopening it restores its own
zoom and position. Explicit zoom remains stable while the window changes size.
**Thumbnails** toggles an optional strip; arrow keys move its focus and Enter opens
the chosen item. On narrow windows, **Shortcuts** expands the keyboard hints.

**Copy path** copies the original source location. **Open folder** opens that
source’s parent directory through the desktop file manager, with visible errors
if it is unavailable. The retained snapshot can still be read when its original
file or folder has disappeared; these actions do not recreate or overwrite it.

Markdown supports **J/K**, Up/Down, Page Up/Down and Home/End for
scrolling. **Q** closes the viewer. Tab and Shift Tab reach set, item and review
actions. The footer shows the effective shortcut for reopening Previews.

## Reading Markdown

**Contents** shows a collapsible heading outline, capped at 200 headings.
The desktop toolbar includes an estimated reading time.
**Find in document**, or Ctrl/Cmd F while the reader has focus, searches literal
text without interpreting it as markup or a regular expression. Enter / Shift
Enter and Previous / Next move through results; Escape closes search before
leaving the reader. Search highlights up to 500 matches and reports when capped.
The reading-size controls range from 80% to 160%; the percentage button resets
to 100%. Text remains selectable, links retain their normal behavior, and only
the document scrolls inside its reading surface. These tools do not change the
stored Markdown snapshot.

## Comparing images

From an image in a set containing at least two images, choose **Compare images**,
select a second image from that set, then **Open comparison**. This is an explicit
mode, not a permanent split in normal viewing. Each image has its own controls.
Linked pan and zoom use image-relative centers; **Unlink pan & zoom** lets you
inspect each independently. Keyboard zoom/pan acts on the last focused pane.
The toolbar names that pane, A or B, and its heading border marks it visually.
**P** toggles the focused image only during an active picking review. Pick A / B
buttons provide the same action. Escape or **Exit comparison** returns to the
single-image viewer without completing a review. Narrow windows stack the panes
in a scrollable area instead of squeezing both horizontally.

## Image reviews

A set published with `hive preview --pick --wait` is an active image review.
**Pick image** or **P** toggles the current image. **Finish review** or **Q**
finishes that review after queued picks are saved, allowing its waiting CLI to
return the selected paths. Back and Escape return to the library without
finishing the review; closing the library also leaves that review unfinished.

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
