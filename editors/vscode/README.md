# Z-Axis: find code on the web

Find code that people wrote, not code a model made up.

Ask a coding question and pick from real snippets on Stack Overflow, in
documentation, tutorials and blogs, each with its **source, author and
license**. Nothing is generated, and no AI model or API key is needed.

![Ask “flatten a list of lists”, pick an answer from Stack Overflow, and it goes into the file with a credit line, as its CC BY-SA license asks](https://raw.githubusercontent.com/4kaws/z-axis/main/docs/demo.gif)

## Use it

Press **Ctrl+Alt+Z** (**Cmd+Alt+Z** on a Mac), or right-click in a file and
choose **Find code on the web**. A panel opens beside your file: type the
question and press **Enter**. Select text first to use it as the question.

| Key | Action |
| --- | --- |
| `↑` / `↓` | move; the code on the right follows |
| `Enter` | insert the code below the cursor, at its indentation |
| `C` | copy the code |
| `O` | open the page it came from |
| `L` | switch the licenses shown: any, permissive, known |
| `/` | ask another question |
| `Esc` | close the panel |

- **Only your language:** in a Python file you get Python.
- **Fitted to your code:** Z-Axis looks at the libraries your code uses near
  the cursor and the function you're in, so "remove duplicates" in a pandas
  file finds pandas answers. Your code stays on your computer; at most a
  library's name goes into a search. Turn it off with `zaxis.useContext`.
- **Paste-ready:** console sessions (`>>> xs.reverse()`) go in without their
  prompts, with what they printed kept as comments.
- **The author's words:** the preview shows what the author wrote around the
  code, so you can tell why it works.

## I'm stuck here (optional, local AI)

**Z-Axis: I'm stuck here…** (**Ctrl+Alt+Shift+Z**) is for when you don't know what to search for. A
model running on your own computer ([Ollama](https://ollama.com), LM Studio
or llama-server) reads your question and the code around the cursor, says
what your code does so far, searches for the missing step, and puts the
snippets that fit your code first, with a short note on why.

It never writes or changes code: snippets go in exactly as their authors
wrote them, with their credit. Its notes stay in the panel. It's off until
you turn on `zaxis.localModel.enabled` (the shortcut or the Command Palette
offers to, the first time), and needs a model downloaded once,
such as `ollama pull gemma3:4b` (3.4 GB) or `ollama pull qwen2.5-coder:7b`
(4.7 GB).

Your code goes only to that model, which must be on your computer or your
own network. Searches get your question, plus the model's suggested
searches only when they have no name, string or number from your code. If
the model isn't there or is too slow, you get the normal results.
[How it works](https://github.com/4kaws/z-axis#im-stuck-here-optional-local-ai).

## Licenses and credit

Every result shows its license. When you insert code whose license asks for
credit (all of Stack Overflow, which is CC BY-SA, and copyleft or unknown
licenses), a one-line comment with the source, author and license goes above
it. Public-domain and permissive code (MIT, BSD, Apache, CC0) goes in without
one. Change this with `zaxis.credit`. Whether you may use the code is still
up to you.

## Settings

| Setting | Default | |
| --- | --- | --- |
| `zaxis.webSearch` | `duckduckgo` | how to find docs and blogs: `searxng`, `brave`, `claude` (optional AI, needs a paid key) or `off` |
| `zaxis.useContext` | `true` | fit searches to the file you're in |
| `zaxis.credit` | `auto` | `always` or `never` add the credit comment |
| `zaxis.license` | `any` | the license filter the panel opens with |
| `zaxis.limit` | `30` | most results from each search |
| `zaxis.localModel.enabled` | `false` | turn on **I'm stuck here…** |
| `zaxis.localModel.name`, `.url`, `.timeout` | `gemma3:4b`, Ollama, `20` | which local model, where, and how many seconds to wait for it |

No keys are needed. To add one (a GitHub token to also search GitHub, a free
Stack Exchange key for more searches a day, or a Brave key), run **Z-Axis:
Save a key or token…**. VS Code keeps it in its secret storage.

Z-Axis is [open source](https://github.com/4kaws/z-axis), and also works in
Neovim, Vim and Emacs: the extension only draws results, and the `zaxis`
program inside it does the searching.
