# Conversation search and local export

Sessions and the search palette offer **Prompts**, **Answers**, and **Both**. Final assistant text is indexed separately from tools and reasoning. An answer match shows the preceding prompt from the same agent/session. Selecting it opens that session's details; **Final answers** expands the indexed answer text. Search results use the command index's credential masking. Existing CLI prompt search keeps its prompts-only behavior.

Sessions uses a conversation list beside a reading panel, with provider icons, a visible result count, search-content controls and a separate option for short or automated conversations. Search and project scope persist when switching to All activity. On narrow windows the list and reading panel stack without hiding conversation actions. Indexed prompts are readable in full within the existing indexing limit.

In a wide reading panel, **Continue with** offers a button for each other
agent. A narrower panel uses the same choices in a searchable menu. Press
`c` to focus the choices. Choosing an agent prepares a draft for review.
Only **Send** starts the handoff. In **Files**, **Open in editor** sits beside
the file details. Select the filename to inspect changes.

All activity groups search, period and provider filters above outcome counters. Selecting a command or file shows its evidence, related session activity and file writers. Failed supporting reads remain explicit errors with retry; they never appear as an empty history. Session detail and favourite-list refreshes discard obsolete responses after selection or scope changes.

Each indexed prompt and answer is capped at 8 KiB at a UTF-8 boundary. Claude text-only final messages, Codex final assistant response items, and Copilot assistant messages without tool requests are supported. Older Claude/Codex records without a completion/channel field use their text-only assistant records. The cache schema upgrade rebuilds the derived index from local sources and also repairs historical failed Copilot write attribution.

Open a session and choose **Export Markdown**, or find **Export this session as masked Markdown** in the command palette. The dialog shows the exact Markdown, highlights `[MASKED]` replacements, and requires review before saving to an absolute `.md` path. Existing files are preserved. Export writes locally with owner-only permissions and uploads nothing. A preview is an immutable snapshot; later transcript changes do not change the saved document. Up to four previews are retained in memory, and saving consumes the preview.

The document reads the selected raw transcript on demand and includes full prompt and final-answer text, commands and known exit codes. Tool output is folded without the timeline's excerpt limits, including successful file-read output and background-command chunks. Private reasoning is excluded. Normal indexing remains bounded at 8 KiB per turn and is not changed by export.

A missing transcript, malformed record, mismatched session or unsupported non-text content blocks the preview with an error. Export does not silently fall back to cached excerpts. The reader fixes its input at the file size when preview starts; incomplete writes require retry. Explicit limits are 128 MiB of transcript input, 64 MiB per record, 32 MiB of extracted text and 8 MiB of rendered Markdown. Exceeding a limit fails the export rather than truncating it.

Sharing masks reuse the command index's credential patterns and additionally cover PEM private keys, IP addresses, dotted hostnames, URL authorities, SSH destinations and labelled hosts. Dotted filenames can also be masked. These are pattern rules, so review the document for sensitive text the rules cannot recognize before sharing it. Original local transcripts are never edited.

## Validation

Adapter fixtures exclude tool/reasoning records and verify final-answer extraction. Service fixtures cover agent/session scoping, prompt association, query filtering, UTF-8 caps, same-length revisions and cache reset. Export fixtures cover all three formats beyond the former turn/output/row limits, background-command exits, credential/network/key masking, safe Markdown, immutable snapshots, unsupported/malformed/failed reads and exclusive local saves. The browser fixture `frontend/scripts/transcripts.browser.mjs` exercises the rendered components against synthetic RPCs, including narrow layouts at 160% scale. It does not launch real agents.

A synthetic benchmark measures index construction at 1,000 and 10,000 answers of roughly 1.1 KiB each, excluding source-item setup; production memory also depends on answer size and prompt context. Run `go test ./internal/search -run '^$' -bench BenchmarkAnswerIndexScale -benchmem` in an isolated test environment to repeat it.
