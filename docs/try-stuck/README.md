# Try "I'm stuck here"

Three small files, each stopped where someone gets stuck. Open one, put the
cursor on the line given, press **Ctrl+Alt+Shift+Z** (or run **Z-Axis: I'm
stuck here…** from the Command Palette, **Ctrl+Shift+P**), and type the
question. The first time, it offers to turn the mode on. If the shortcut
does nothing, use the Command Palette: on some keyboard layouts (AltGr,
like Romanian or German) Ctrl+Alt types letters instead.

| File | Cursor on | Ask |
| --- | --- | --- |
| [fib.py](fib.py) | `return fib(n - 1) + fib(n - 2)` | I'm stuck making my fibonacci fast |
| [downloads.js](downloads.js) | `const res = await fetch(url);` | make these download at the same time |
| [words.go](words.go) | the empty line after `words := …` | show the 10 most common words |

The panel's header says, in the model's words, what your code does so far
and what fits; the results that fit your code come first, marked **✦ fits**,
with the model's note on why in the preview. What you insert is the
published code, exactly as written, with its credit line when the license
asks for one.

Needs the model first: `ollama pull gemma3:4b` (3.4 GB), and
`zaxis.localModel.enabled` on. See
[the README](../../README.md#im-stuck-here-optional-local-ai).
