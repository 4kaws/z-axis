# Z-Axis

Find code that people wrote, not code a model made up.

![In VS Code: ask “flatten a list of lists”, pick an answer from Stack Overflow, and it goes into the file with a credit line, as its CC BY-SA license asks](docs/demo.gif)

Z-Axis searches Stack Overflow, GitHub, documentation and blogs from your
editor and shows real snippets in a quick picker, each with its **source,
author and license**. Insert one, and when its license asks for credit, a
credit comment comes with it.

It never generates or changes code, and it needs **no AI model or API key**.
Works in **VS Code, Neovim, Vim and Emacs**.

> "use AI but bring back the traceability": Tsoding, in
> [the clip](https://www.youtube.com/watch?v=GS8NXpDk4HM) that inspired this project

```
╭ how do I reverse a list ─────────────────────────╮╭ CC-BY-SA-4.0 share-alike ────────────────────╮
│CC-BY-SA-4.0 ▲1.7k✓  SO How do I reverse a list…  ││ https://stackoverflow.com/a/3940144  by cod… │
│CC-BY-SA-4.0 ▲1.5k   SO How do I reverse a list…  │││ To get a reversed list, apply `reversed`    │
│MIT          ★2.3k   GH someone/utils: lists.py   ││xs = [0, 10, 20, 40]                          │
│...                                               ││list(reversed(xs))                            │
│                                                  ││# [40, 20, 10, 0]                             │
╰──────────────────────── 26 results · license: any╯╰─ ⏎ insert  y copy  o open source  L license ─╯
```

## Features

- **Real code, verbatim:** Stack Overflow answers and GitHub code, plus docs,
  tutorials and blogs if you turn on web search.
- **A license on every result**, and a filter: any, permissive, known, or SPDX ids.
- **Credit only when it's asked for:** share-alike, copyleft and unknown
  licenses get a one-line credit comment; MIT, BSD, Apache-2.0 and public
  domain code don't.
- **Paste-ready:** console sessions (`>>>`, `irb>`, `$ `…) go in without
  their prompts, with their output as comments.
- **The author's explanation** next to the code in the preview.
- **Fitted to your file:** only your language, and the libraries near the
  cursor (pandas, React…) steer the search. Your code stays on your computer.
- **One core, four editors:** a single Go program does the searching; each
  editor plugin only draws the picker.
- **Optional, "I'm stuck here":** a model running on your own computer reads
  the code you have so far and puts the snippets that fit it first. It
  never writes code. Off unless you turn it on; see
  [below](#im-stuck-here-optional-local-ai).

## Install

**1. The `zaxis` program.** Needs [Go](https://go.dev/dl/) 1.25 or newer.
Skip this for VS Code: the extension includes `zaxis`.

```sh
git clone https://github.com/4kaws/z-axis
cd z-axis
go build -o bin/zaxis ./cmd/zaxis      # bin/zaxis.exe on Windows
```

Put `bin/` on your `PATH`, or give your editor its full path (see
[Configuration](#configuration)).

**2. Your editor.**

<details open>
<summary><b>VS Code, Cursor, Windsurf, VSCodium</b></summary>

Search `z-axis` in the Extensions view. VS Code installs it from the
[Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=junesdata.zaxis);
Cursor, Windsurf and VSCodium from [Open VSX](https://open-vsx.org/extension/junesdata/zaxis).
It comes with `zaxis` for your platform.

To build it yourself instead, on Windows (builds and installs):

```powershell
.\scripts\install-vscode.ps1
```

On any system, `go run ./scripts/vsix` builds
`dist/zaxis-<version>-<platform>.vsix` (`-target linux-x64`, `darwin-arm64`…
or `all`). Install it from the Extensions view: **…** → **Install from
VSIX…**. To try it without installing, open `editors/vscode` in VS Code and
press **F5**.
</details>

<details>
<summary><b>Neovim</b> (0.10+)</summary>

With [lazy.nvim](https://github.com/folke/lazy.nvim):

```lua
{
  "4kaws/z-axis",
  cmd = "ZAxis",
  config = function(plugin)
    vim.opt.rtp:append(plugin.dir .. "/editors/nvim")
    require("zaxis").setup({})   -- options: see Configuration
  end,
}
```
</details>

<details>
<summary><b>Vim</b> (8.2+ with <code>+popupwin</code>)</summary>

With [vim-plug](https://github.com/junegunn/vim-plug):

```vim
Plug '4kaws/z-axis', { 'rtp': 'editors/vim' }
```

Or `set runtimepath+=/path/to/z-axis/editors/vim`.
</details>

<details>
<summary><b>Emacs</b> (27.1+)</summary>

```elisp
(add-to-list 'load-path "/path/to/z-axis/editors/emacs")
(autoload 'zaxis "zaxis" nil t)
(global-set-key (kbd "C-c z") #'zaxis)
```
</details>

## Usage

Open the picker, type a question in plain words, pick a result. Selected
text (the region in Emacs) becomes the question.

| | VS Code | Neovim and Vim | Emacs |
| --- | --- | --- | --- |
| Open | `Ctrl+Alt+Z` (`Cmd+Alt+Z` on Mac) | `:ZAxis [question]` | `M-x zaxis` |
| Move | `↑` `↓` or `j` `k` | `j` `k` | `n` `p` or `j` `k` |
| Insert at the cursor | `Enter` | `Enter` | `RET` |
| Copy | `C` | `y` | `y` |
| Open the source page | `O` | `o` | `o` |
| Cycle the license filter | `L` | `L` | `L` |
| Scroll the preview | mouse | `Ctrl-d` `Ctrl-u` | `SPC` `DEL` |
| Close | `Esc` | `q` or `Esc` | `q` |

Code goes in below the cursor at its indentation. A Stack Overflow answer
(CC BY-SA, so it keeps its credit) that was a console session comes in as:

```python
# Source: https://stackoverflow.com/a/3940144 by codaddict (license: CC-BY-SA-4.0)
xs = [0, 10, 20, 40]
list(reversed(xs))
# [40, 20, 10, 0]
```

### Command line

```sh
zaxis --lang python how do I reverse a list
zaxis --lang go --license permissive read a file line by line
zaxis --lang python --web reverse a list             # docs, tutorials, blogs too
zaxis --lang python --context app.py --cursor 42 remove duplicates
zaxis search --json --lang rust -- parse json        # what the editors run
```

| Flag | Meaning |
| --- | --- |
| `--lang` | language, as an editor names it: `python`, `cpp`, `typescriptreact`… |
| `--license` | `any` (default), `permissive`, `known`, a kind, or SPDX ids like `MIT,Apache-2.0` |
| `--web`, `--engine` | also search the web, and with which engine (see [Web search](#web-search)) |
| `--context`, `--cursor` | your file and cursor line, to fit results to your code |
| `--sources` | only these: `stackoverflow`, `github`, `web` |
| `--stuck`, `--model`, `--model-url`, `--model-timeout` | "I'm stuck here" with a local model (see [below](#im-stuck-here-optional-local-ai)) |
| `--limit`, `--timeout`, `--no-cache`, `--json` | result count (20), patience, skip the 7-day cache, JSON output |

`zaxis --help` lists everything.

## Configuration

Nothing needs configuring to start. Editor options:

| | VS Code setting | Neovim `setup{}` / Vim `g:zaxis` | Emacs | Default |
| --- | --- | --- | --- | --- |
| The `zaxis` program | `zaxis.path` | `cmd` | `zaxis-command` | `zaxis` on `PATH` (VS Code: its own copy) |
| License filter | `zaxis.license` | `license` | `zaxis-license` | `any` |
| Most results | `zaxis.limit` | `limit` | `zaxis-limit` | 30 |
| Credit comment | `zaxis.credit` | `credit` | `zaxis-credit` | `auto`; or `always`, `never` |
| Web search | `zaxis.webSearch` | `web` | `zaxis-web` | VS Code `duckduckgo`, others off |
| Fit to your file | `zaxis.useContext` | `context` | `zaxis-context` | on |
| "I'm stuck here" | `zaxis.localModel.enabled`, `.name`, `.url`, `.timeout` | `local_model` (`true`, or `{ name, url, timeout }`) | `zaxis-local-model`, `-url`, `-timeout` | off |

Optional keys, as environment variables (in VS Code, **Z-Axis: Save a key or
token…** keeps them in its secret storage):

| Variable | Effect |
| --- | --- |
| `ZAXIS_STACKEXCHANGE_KEY` | a free [Stack Apps](https://stackapps.com/apps/oauth/register) key: 10,000 requests a day instead of 300 |
| `GITHUB_TOKEN` | adds GitHub results (its code search needs a token) |
| `ZAXIS_SEARXNG_URL`, `ZAXIS_BRAVE_KEY` | for the `searxng` and `brave` engines |
| `ANTHROPIC_API_KEY` | only for the optional `claude` engine |

## Web search

With web search on, a search engine picks pages, then **zaxis downloads each
page itself and copies its code blocks exactly as shown**.

| Engine | Needs | |
| --- | --- | --- |
| `duckduckgo` | nothing | the default; after many quick searches it pauses for a few minutes, and zaxis doesn't get around that |
| `searxng` | `ZAXIS_SEARXNG_URL` | your own [SearXNG](https://docs.searxng.org/), with JSON output on |
| `brave` | `ZAXIS_BRAVE_KEY` | [Brave Search API](https://brave.com/search/api/) |
| `claude` | Anthropic API key (paid) | optional AI: Claude picks the pages; it never writes the code |

A web page's license is what the page says. A few documentation sites are
known (MDN code samples CC0, Python docs 0BSD, Rust docs MIT/Apache-2.0, Go
docs BSD-3-Clause); any other page shows **license unknown**.

## Licenses and credit

| Kind | Examples | What reuse asks of you | Credit comment |
| --- | --- | --- | --- |
| `public-domain` | CC0-1.0, Unlicense, 0BSD | nothing | no |
| `permissive` | MIT, BSD, Apache-2.0 | keep the notice | no (yes for CC BY) |
| `weak-copyleft` | MPL-2.0, LGPL | changes to that file stay open | yes |
| `copyleft` | GPL, AGPL | the whole work uses the same license | yes |
| `share-alike` | CC BY-SA (all of Stack Overflow) | credit the author, share alike | yes |
| `none` | a repository with no license | you may not reuse it | yes |
| `unknown` | couldn't be identified | check it yourself | yes |

`--license permissive` means public domain and permissive. Set the credit
option to `always` to credit everything (MIT and BSD ask you to keep their
notice when you ship substantial parts). Z-Axis tells you the license;
whether you may use the code is still your call.

## I'm stuck here (optional, local AI)

Sometimes the question is "what's the next step in *this* code", not a
search you know how to type. "I'm stuck here" hands that to a model running
on your own computer:

1. It reads your question and the code around the cursor, says in one line
   what your code does so far, and suggests up to 3 searches for the
   missing step.
2. zaxis searches with your question and those suggestions, exactly as a
   normal search.
3. The model reorders what was found, by number only, so the snippets that
   fit your code come first, with a one-line note on why for the top few.

Snippets are still shown and inserted **exactly as their authors wrote
them**, with source, author and license. The model never writes, fixes or
adapts code, and its words (the summary, the notes) appear only in the
picker, marked as the local model's: never in your file or a credit line.
If the model is off, missing, slow or answers nonsense, you get the normal
results and a line saying so.

**Set it up.** Install [Ollama](https://ollama.com) (or use
[LM Studio](https://lmstudio.ai) or llama.cpp's `llama-server`), then
download a model, once:

```sh
ollama pull gemma3:4b            # 3.4 GB, the default
ollama pull qwen2.5-coder:7b     # 4.7 GB, a coding model to try instead
```

Then turn it on: `zaxis.localModel.enabled` in VS Code,
`local_model = true` in Neovim's `setup{}` (`'local_model': v:true` in
Vim's `g:zaxis`), `(setq zaxis-local-model t)` in Emacs. A model other than
the default goes in `zaxis.localModel.name` / `local_model = { name = "qwen2.5-coder:7b" }`
/ `(setq zaxis-local-model "qwen2.5-coder:7b")`; LM Studio
(`http://localhost:1234/v1`) or `llama-server` (`http://localhost:8080/v1`)
in the URL setting.

| | VS Code | Neovim and Vim | Emacs | Command line |
| --- | --- | --- | --- | --- |
| Ask | `Ctrl+Alt+Shift+Z` (`Cmd+Alt+Shift+Z` on Mac), or **Z-Axis: I'm stuck here…** in the Command Palette or right-click menu | `:ZAxisStuck [question]` | `M-x zaxis-stuck` | `zaxis --stuck --context app.py --cursor 42 make this faster` |

In VS Code the shortcut works with the mode off too: it offers to turn it
on. With a keyboard layout where Ctrl+Alt types letters (AltGr, as on many
European layouts), use the Command Palette instead.

The model loads while you type (the first load from disk can take a minute;
after that each question adds a few seconds). `zaxis check-model` says
whether the model answers, and how fast.

**What stays on your computer.**

- The model must run on your computer or your own network: zaxis refuses
  any other address (`localhost`, private and link-local addresses, and
  names like `mybox.local` are fine), and never sends it through a proxy.
- The model sees your question, the names of the libraries you import and
  of the function you're in, and a bounded excerpt of the file: its import lines and the lines around the
  cursor (from 30 lines above, or the start of the function you're in if
  that's further up, to 12 lines below; at most 4,000 characters, never the
  whole file). To reorder, it also sees the snippets that were found.
- Stack Overflow, GitHub and the web get your question as you typed it,
  and the model's suggested searches **only after a privacy check**: a
  suggestion is held back if it looks like code, is longer than 10 words
  or 80 characters, or has a word from your code that isn't public: a name you defined, a
  word from a string or comment, or a number of 3 or more digits. Words
  that are also in your question, a library's name, what you use from the
  standard library (`json.Unmarshal`), the language's own words, and
  general programming words pass. The picker lists what was held back ("Kept on this
  computer").
- Web search, when it's on, gets only your question and the first
  suggestion, so as not to flood the search engine.

How well it works: [docs/stuck-eval.md](docs/stuck-eval.md). On 21 cases
of someone stuck in their own code, it put a fitting snippet in the first
three results in 15, against 10 for the normal search, for about 3 seconds
more a question.

## Privacy

- No AI model is used unless you choose the `claude` engine or turn on
  ["I'm stuck here"](#im-stuck-here-optional-local-ai), whose model runs on
  your own computer.
- Your file is read on your computer to fit the search; at most a library's
  name (say `pandas`) goes into a query. In "I'm stuck here", the model's
  suggested searches go too, after a check that drops any with a name or
  string from your code.
- zaxis talks only to the sources it searches, and caches their answers on
  disk for 7 days.

## How it works

```
editor plugin (thin)  ──  zaxis search --json  ──►  zaxis (Go, one binary)
  draws the picker                                    ├─ sources: Stack Overflow, GitHub, the web
                                                      ├─ pulls out code blocks, verbatim
                                                      ├─ filters by license, removes duplicates, ranks
                                                      └─ caches answers on disk for 7 days
```

| Path | What |
| --- | --- |
| `cmd/zaxis` | the command-line program |
| `internal/source/*` | Stack Overflow, GitHub and web sources |
| `internal/htmlcode` | code blocks and the author's words from HTML |
| `internal/console` | makes console sessions pasteable |
| `internal/codelang`, `internal/codectx` | detects a block's language; reads your file for context |
| `internal/license`, `internal/engine` | license kinds and filters; runs, dedupes and ranks |
| `internal/localmodel`, `internal/stuck` | "I'm stuck here": the local model's API, the steps around it and the privacy check |
| `editors/{vscode,nvim,vim,emacs}` | the editor plugins |
| `scripts/` | VS Code packaging (`vsix`), try-it scripts, and `stuckeval` (the evaluation of "I'm stuck here") |

## Development

```sh
go test ./...
cd editors/vscode && npm test && node test/run-vscode.js    # unit, then a real VS Code
nvim --headless --clean -l editors/nvim/tests/picker_test.lua
vim -Nu NONE -i NONE -es -S editors/vim/tests/picker_test.vim
emacs --batch -Q -L editors/emacs -l editors/emacs/test/zaxis-test.el -f ert-run-tests-batch-and-exit
```

Each editor also has a `live_test` that runs the real `zaxis` against Stack
Overflow (needs the network). Pull requests are welcome. Releasing the VS
Code extension: [RELEASING.md](RELEASING.md).

## Roadmap

- Telescope, fzf-lua and snacks.picker adapters for Neovim
- More sources: Rosetta Code, MDN, tldr pages

## License

[MIT](LICENSE). Code you find with Z-Axis keeps its own license.
