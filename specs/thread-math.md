# Thread Markdown math

- A1. Render existing and new Markdown messages with `$…$` and `\(…\)` inline, `$$…$$` and `\[…\]` in display mode, including multiline Black-76 formulas. Keep wide displays scrollable.
- A2. Preserve currency, escaped dollars, inline code and fenced code. Keep invalid formulas readable and prevent untrusted TeX from adding links or external resources.
- A3. Load KaTeX and its CSS only for math, using same-origin hashed WOFF2 assets and existing cache policy. Verify with the built reader in Chrome.
