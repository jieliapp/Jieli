# Bounded thread reader (issue #1)

Scope: web thread and share readers. Keep existing detail, JSON and Markdown exports intact. No destructive storage migration. Baseline at `22bbe4a`: 5,073 synthetic messages, 202,514,691 response bytes, 6.35 s to headers on local loopback.

- A1: first request returns metadata and an indexed ascending page, without loading search text or scanning/decompressing the whole transcript for sidebar stats. Use stored stats only; absent context usage is unknown, not zero.
- A2: up to 100 entries and approximately 1 MiB of JSON per page. Single over-budget messages have a position/size placeholder; explicit expansion retrieves the original. Empty and sparse pages terminate, no gaps or repeats.
- A3: each read resolves current owner/share access. Continuations and expansion are scoped to the same thread and message revision; report a conflict on rewrite, including same-count replacements.
- A4: render the first batch immediately. On open or explicit load-more, target two additional viewport heights of visible message content; stop after three pages or end of transcript. No background draining. Preserve tool pairs across pages, retries, and in-place expansion.
- A5: compare a 5,073-message, ~200 MB synthetic dataset on real SQLite and HTTP, verify query plan and browser behavior on desktop/mobile. Target local first message visible within 2 s; distinguish measurements from guarantees. Verify short threads and full exports.

## Bidirectional reader (replaces explicit load-more in A4)

- B1: The rail lists all text/image prompts in order, with bounded previews, independently of the loaded page. Uploads materialize the index; existing threads index only candidate user/human rows on first access. All reads check the same revision and access as the transcript.
- B2: Jump directly to the selected position. The mounted window is contiguous in stored order, never a concatenation of disconnected ranges. Extend before/after exclusively and return rows in ascending order even for reverse reads, sparse positions and byte-limited pages.
- B3: Loading above preserves the visible reading position. Absolute message identities and tool/result pairing survive page boundaries, including a result loaded before its call.
- B4: Scroll intent near an edge loads that direction, including touch, keyboard and a viewport too short to scroll. No normal pagination button, duplicate in-flight request or stationary background drain; retry the failed operation explicitly. Latest navigation wins.
- B5: The down arrow jumps to the end of the transcript, not the last prompt or downloaded page. Fetch at most one revision-bound tail page (`before=end`), or none if already at the tail. Continue upward using the returned `prev_before`.
- B6: Show the conversation header only when the window includes the start. After a jump that replaces the window, show the target immediately and prefetch at most one earlier page if less than one viewport of history is above it. While waiting at the upper edge, show a loading line instead of the header. Preserve the reading position even when the prepended page restores the header.

## Reproduce

Run `npm --prefix frontend run build`, then `python3 scripts/thread-reader-fixture.py` (Go, Python 3 and `zstd` required). It uses a fresh temporary database, local-only ephemeral port, and no application credentials. Open the printed URLs; press Enter to remove the fixture. `/threads/T-small` exercises a one-message thread. `/web/share/compact` places a tool call at the end of one page, its result on the next, and a giant message after the third batch. With Playwright CLI open on the fixture origin in Chromium, run `playwright-cli run-code --filename scripts/thread-reader-seams.js` to exercise both directions, including touch input and an open work group spanning two pages.

## Verification on loopback

| Criterion | Evidence |
| --- | --- |
| A1 | The large fixture includes ~200 MB of search text. SQLite reports `SEARCH thread_messages USING INDEX idx_thread_reader_position (thread_id=? AND position>?)`, no temporary sort. Neither browser reader requested the full detail endpoint. |
| A2 | Real SQLite/HTTP tests exercise sparse positions, empty continuation, multi-entry JSON escaping that crosses the budget, and exact expansion. Unreadable out-of-page data does not affect the first page. When a compressed blob alone exceeds budget, the placeholder reports its zstd size instead of reading it to determine its original size. |
| A3 | Two authenticated users with the same provider ID cannot reuse each other's cursor; a real same-count re-upload invalidates the earlier revision. Revoking the synthetic share while open made the browser's next request return 404 and stop. Revisions change in the same write transaction as the messages. |
| A4 | Chrome rendered the compact conversation, stopped at three requests, paired the cross-page tool result, retried an interrupted continuation, and displayed the full oversized message in place without closing the expanded tool. |
| A5 | Local Chrome, new browser contexts: first visible message in 219 ms at 1440×900 (thread route) and 366 ms at 390×844 (share route); each requested one 1,039,173-byte page. Short thread: 62 ms, one 645-byte response. Full exports: 5,073 JSON messages (202,514,653 bytes) and 5,073 Markdown headings (202,422,899 bytes). Mobile viewport emulation, not a physical phone or the reporter's Windows/nginx deployment. |
| B1 | SQLite/HTTP tests cover upload, rewrite, bounded previews, image-only historical prompts, skipping unreadable assistant blobs and share revocation. On the 521-message fixture the rail shows all five prompts before loading a second page. |
| B2 | Desktop thread and narrow share readers issue exactly `from=500`, `before=500`, `before=400` after the initial page, without downloading intervening pages. Mounted messages are unique and ordered; HTTP tests cover sparse and byte-limited reverse pages. |
| B3 | Chromium checks the same visible message stays within 3 CSS pixels after each prepend, the later-loaded call displays its earlier-loaded result, and an expanded work item retains its contents and position when older work joins its group. |
| B4 | Browser checks use wheel, CDP touch and keyboard. Collapsed history stops at three batches until new input. Component tests also check same-cursor retry and a late response from a superseded jump. |
| B5 | In Chromium the desktop thread and narrow share reader jump to message 521 with `before=end`, then request `before=421` and `before=321` on upward scroll. Clicking the arrow again makes no request. The collapsed-work fixture verifies that a later-loaded tool call picks up its tail-page result without closing or shifting the open item. SQLite/HTTP tests cover sparse positions, byte limits, revision changes and revoked access on the tail read. |

After adding the rail, a loopback Chromium smoke run on 5,073 messages reached a visible message in 189 ms (desktop) and 599 ms (narrow share view); the short thread took 130 ms. Each made one body request and one independent index request. These are individual local observations, not production latency guarantees. The first index request for a historical thread still costs the sum of its compressed user/human messages to read and decode; subsequent requests read only the persisted previews. Sequential reading still re-normalizes the contiguous loaded window for tool pairing; a jump to an unloaded prompt replaces it rather than growing a disjoint window.

The first request combines metadata and entries. Continue with `after=<next_after>&revision=<revision>`; expand via `messages/<position>?revision=<revision>`. Read endpoints use the same thread/slug identity as their respective page. The byte budget applies to message entries rather than gzip transfer or arbitrary metadata. Unavailable historical context usage is omitted rather than recomputed by scanning every message. Opening many pages manually retains and re-normalizes loaded entries to resolve cross-page tool pairs; no full-history background loading or virtualization of the entire DOM is implied.
