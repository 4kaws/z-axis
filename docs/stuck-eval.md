# How well "I'm stuck here" works

**In short:** on 21 cases where someone is stuck partway through their own
code, "I'm stuck here" with `gemma3:4b` put a fitting snippet in the first
three results in **15 of 21** cases, against **10 of 21** for the plain
search, and first in 10 against 7. It costs about **3 seconds** a question
on a laptop GPU once the model is loaded. When the model misreads the code,
it can push a right answer down (1 case of 21).

The numbers come with caveats, below: the cases are few, the cases and the
feature were written together, and the analysis prompt was changed after
this run (it gave a small model an example to copy; see
[What went wrong](#what-went-wrong)). The changed prompt hasn't been
measured on hit rates yet.

**Since then** ([round 2](#round-2-ranking)): the model's order is fused
with the searches' order, which on the same searches took hit@1 from 10 to
12 of 21 with hit@3 unchanged, and 8 held-out cases were added. The live
measurement of both, before and after, waits for Stack Exchange's daily
limit; these round-2 figures are not final.

## What was measured

- **24 cases** in [scripts/stuckeval/cases.go](../scripts/stuckeval/cases.go):
  Python 8, JavaScript and TypeScript 6, Go 5, Java 2, Rust 2, C# 1. Each
  is a file cut off where someone is stuck (the cursor marked), a question
  in the words such a person types ("make these run at the same time",
  "it hangs forever sometimes"), and what a fitting snippet's code must
  contain, written down before any run (`add_subparsers`,
  `DisallowUnknownFields`, `asyncio.gather` or `create_task`…).
- **Three ways to search**, with the real `zaxis` program:
  - *Plain:* the question alone, as from the command line.
  - *Fitted, no AI:* `--context` and `--cursor`, what the editors do by
    default: the file's libraries and function steer the search.
  - *I'm stuck here:* `--stuck` with `gemma3:4b`.
- **Stack Overflow only**, 20 results at most, so the three see the same
  source (GitHub needs a token; web search throttles).
- **hit@1**: the first snippet fits. **hit@3**: one of the first three
  does, what you see without scrolling. **Found**: one is anywhere in the
  results; this favours "I'm stuck here", which runs up to 4 searches.
- **Machine:** a laptop with an RTX 3060 (6 GB), i5-12500H, 16 GB RAM.
  `gemma3:4b` from Ollama (3.4 GB, Q4_K_M).

24 cases were written; 22 ran before Stack Exchange's limit of 300
requests a day (without a key) ran out. The figures below leave out
`py-fib-fast` too, as its answer was in the prompt (¹).

## Results

| | hit@1 | hit@3 | found |
| --- | --- | --- | --- |
| Plain | 7 of 21 (33%) | 10 of 21 (48%) | 13 of 21 (62%) |
| Fitted, no AI | 7 of 21 (33%) | 10 of 21 (48%) | 14 of 21 (67%) |
| **I'm stuck here** | **10 of 21 (48%)** | **15 of 21 (71%)** | 20 of 21 (95%) |

Against the plain search, "I'm stuck here" turned 6 misses into a fitting
snippet in the first three (pandas, asyncio, Flask, debounce, a 5 GB file
in Node, bounded Go workers) and lost 1 (the CORS case). Where the plain
search already did well (`go-read-lines`, `rust-read-lines`,
`js-fetch-timeout`) it did as well. The fitted search without AI did no
better than plain on these cases: it adds the libraries the file uses, but
here the missing step is usually something the file doesn't use yet.

**Time.** The model's two steps took a median 1.6 s (p90 2.0 s) to read
the code and 1.3 s (p90 1.4 s) to reorder the results, so a question took
about 3 s more than a plain search: 3.8 s against 0.7 s with uncached
searches. Its extra searches run in parallel with the question's. Loading
the model is extra: 0.4 s when it's in memory, 6 to 15 s when Ollama has to
load it again (it unloads a model after 5 idle minutes), 86 s the very
first time after the download. The editors start loading it when the
picker opens, while you type.

**Privacy check.** The model suggested 66 searches; 2 were held back: `react
useState data loading` (React's name, but imported by name, which the check
can't tell from a name of your own) and `go sort structs by time published`
(`Published` is a field in that file). Every search that went out used
only words from the question, library and language names, and general
programming words. The model's answers never failed to parse: 0
fallbacks.

## Case by case

| Case | Question | Passes if the code has | Plain | Fitted, no AI | I'm stuck here |
| --- | --- | --- | --- | --- | --- |
| py-fib-fast ¹ | I'm stuck making my fibonacci fast | `lru_cache\|@cache\b\|@memoize\|memo\[\|memo\.get\|in memo\|cache\[\|in cache` | — | — | first |
| py-pandas-dedupe | remove the duplicates but keep the newest one | `drop_duplicates\([^)]*keep\s*=` | — | — | top 3 |
| py-requests-retry | how do I retry when it fails | `HTTPAdapter\|Retry\(\|@retry\|tenacity\|backoff` | first | first | first |
| py-argparse-subcommands | add a second command like git does | `add_subparsers` | — | — | — |
| py-asyncio-gather | make these run at the same time | `asyncio\.gather\|create_task\|TaskGroup\|as_completed` | — | — | top 3 |
| py-json-datetime | it says Object of type datetime is not JSON serializable | `default\s*=\|JSONEncoder\|isoformat` | top 3 | top 3 | first |
| py-sqlite-many | this is really slow for 100k rows | `executemany` | — | — | lower |
| py-flask-json | how do I read the data the client sent | `request\.get_json\|request\.json\b` | — | — | first |
| js-fetch-timeout | give up if it takes too long | `AbortController\|AbortSignal\.timeout\|Promise\.race` | first | first | first |
| js-debounce | stop it firing on every keystroke | `clearTimeout\|debounce` | lower | lower | first |
| jsx-react-load | load the data when the component shows up | `useEffect\(` | — | lower | lower |
| js-node-big-file | the file is 5GB and it crashes | `createReadStream\|readline\.createInterface\|for await` | — | — | top 3 |
| js-express-cors | the browser blocks my requests from another port | `cors\(\|Access-Control-Allow-Origin` | first | first | lower |
| ts-sort-two-keys | sort them by age and then by name | a `sort(` that chains two comparisons with `\|\|`, or `localeCompare` | top 3 | top 3 | first |
| go-http-timeout | it hangs forever sometimes | `Timeout:\|context\.WithTimeout\|SetDeadline` | top 3 | top 3 | first |
| go-bounded-workers | do these in parallel but at most 5 at once | `make\(chan [^,]+, *\w+\)\|SetLimit\|semaphore\|for i := 0; i < \w+; i\+\+ \{\s*(wg\.Add\|go )` | — | — | first |
| go-json-strict | fail if the JSON has fields I don't know about | `DisallowUnknownFields` | lower | lower | lower |
| go-read-lines | read it line by line instead of all at once | `bufio\.NewScanner\|bufio\.NewReader\|ReadString\(` | first | first | first |
| go-sort-structs | sort them newest first | `sort\.Slice\|slices\.SortFunc\|sort\.Sort\(` | first | first | top 3 |
| java-read-file | is there a simpler way to read the whole file | `Files\.(readString\|readAllLines\|readAllBytes\|lines)` | lower | lower | lower |
| java-count-words | count the words in a shorter way | `\.merge\(\|getOrDefault\|groupingBy\|\.counting\(\)` | first | first | top 3 |
| rust-read-lines | go through it line by line without loading it all | `BufReader` | first | first | first |
| rust-word-count | count how often each word appears | `entry\([^)]*\)\s*\.or_(insert\|default)` | not run | not run | not run |
| cs-ui-freeze | the window freezes while it downloads | `async\s+void\|await\s` | not run | not run | not run |

*first*: the first snippet fits; *top 3*: one of the first three;
*lower*: further down; *—*: none of the results.

¹ The analysis prompt's example was a Fibonacci one, "python memoize
recursive function". The model searched for exactly that, so this case
doesn't count.

## What went wrong

**An example to copy.** The analysis prompt showed one example summary and
search, both about a slow recursive Fibonacci. In the argparse case the
model understood the code ("a program that takes text and tags… wants to
add a second command, similar to git") and then searched for Python
memoization anyway, three times; and the Fibonacci case got its answer for
free. The prompt now describes what a search should name (the language, a
library if the step needs one, and what the step must do) without an
example. With it, `gemma3:4b` read all 24 cases again (`stuckeval -plans`,
no searching): no copying, a median 1.7 s (p90 2.1 s), and argparse now
searches `python argparse add command`. The searches, before and after:

| Case | Searched for, measured prompt | Searched for, fixed prompt |
| --- | --- | --- |
| py-fib-fast | python memoize recursive function · fibonacci dynamic programming python · optimize recursive fibonacci python | Python recursive Fibonacci implementation · Python Fibonacci number optimization · Python Fibonacci memoization techniques |
| py-pandas-dedupe | remove duplicate rows pandas · keep newest record python · pandas duplicate row handling | Python pandas remove duplicates · Keep newest record pandas · Pandas duplicate removal newest |
| py-requests-retry | python retry requests failed · handle request errors python · python try except requests timeout | Python requests retry library · Python HTTP retry function · Python requests error handling retry |
| py-argparse-subcommands | python memoize recursive function · python decorator for caching · python recursive function with memoization | python argparse add command · python argparse handle multiple tags · python argparse process command line |
| py-asyncio-gather | python asyncio concurrent execution · aiohttp concurrent requests · python aiohttp parallel execution | Python asyncio concurrent execution · aiohttp async web page fetching · Python run tasks simultaneously |
| py-json-datetime | python datetime json serialize · convert datetime to json · python json encode datetime | Python datetime JSON encode · Convert datetime to JSON · Python serialize datetime to JSON |
| py-sqlite-many | python sqlite3 bulk insert performance · optimize sqlite3 insert large dataset · python sqlite3 batch insert speed | python sqlite3 bulk insert · python sqlite3 insert multiple rows · python sqlite3 batch insert performance |
| py-flask-json | python flask post request data · read json data flask · access request body flask | python flask post data · flask read request body · python handle json request |
| js-fetch-timeout | javascript timeout fetch request · javascript handle fetch timeout error · javascript abort fetch request timeout | javascript timeout fetch request · javascript fetch timeout error handling · javascript async timeout for fetch |
| js-debounce | stop event listener firing on keypress · javascript event listener delay · javascript event listener debounce | JavaScript event listener debounce · Stop event listener on input · JavaScript delay input event |
| jsx-react-load | react fetch data component · javascript load data component · *held back:* react useState data loading | javascript fetch data component · react useEffect load data · *held back:* react useState data loading |
| js-node-big-file | optimize large file reading javascript · javascript stream large file processing · javascript memory management large text | JavaScript file processing error count · Node.js read large file line by line · JavaScript filter lines for error strings |
| js-express-cors | javascript express api endpoint example · javascript express json response handling · javascript express server listening port | JavaScript Express port listening · Node.js server port blocking · Express app request handling |
| ts-sort-two-keys | typescript sort array by multiple criteria · typescript sort array by age and name · typescript array sort stable | TypeScript sort array by age · JavaScript array sort by multiple criteria · TypeScript sort array by object properties |
| go-http-timeout | go error handling retry · go http request timeout · go response body read error | Go HTTP response handling error · Go read HTTP response body · Go handle HTTP errors timeout |
| go-bounded-workers | go concurrency goroutines channels · go waitgroups concurrent execution · go parallel processing limit concurrency | Go parallel processing goroutines · Go concurrency channel limit · Go concurrent tasks queue |
| go-json-strict | go handle json errors · go unmarshal json validation · go json schema validation example | go json unmarshal error handling · go struct json validation · go json error check config |
| go-read-lines | go read file line by line · go iterate over file content · go read file line by line error handling | Go read file line by line · Go read file line by line library |
| go-sort-structs | sort slice by time in go · golang sort time slice newest first · *held back:* go sort structs by time published | sort slice go by time · go sort time slice newest · sort structs by time go |
| java-read-file | Java read file line by line · Java read entire file into string · Java file reading best practices | Java file reading whole content · Java read file to string · *held back:* Java FileReader read all bytes |
| java-count-words | Java HashMap word counting algorithm · Java Map frequency counting implementation · Efficient word counting in Java | Java HashMap word counting loop · Java Map word frequency implementation · Java count words in array code |
| rust-read-lines | Rust file reading line by line · Rust read to string without loading · Rust string processing line by line | Rust read file line by line · Rust file processing line iterator · Rust filter lines by string content |
| rust-word-count | — | Rust HashMap word counting example · Rust collections word frequency count · Rust HashMap count occurrences in string |
| cs-ui-freeze | — | Handle HTTP download C# · C# async download to textbox · *held back:* C# HttpClient asynchronous download |

The hit rates with the new prompt need a rerun with Stack Exchange's quota
back (below).

**Misreading the code.** In `js-express-cors` ("the browser blocks my
requests from another port") the model decided the server was "missing
request handling logic" and searched for Express basics, not CORS. The
plain search had a fitting answer first; "I'm stuck here" ranked it below
the first three. In the first run it fell out of the results entirely,
because the snippets the model ranks were simply the 10 best scored; now
the plain search's first 3 are always among them, so a misreading can push
them down but not lose them. Measured again from the cache, that change
left hit@3 the same, brought the CORS answer back into the list, and moved
the asyncio case's fitting snippet from first to second or third.

**Right answers moved down a little.** In `go-sort-structs` and
`java-count-words` the plain search's fitting first snippet ended up second
or third: still in view, but not first.

**Being careful costs some searches.** With the new prompt 3 of 71
suggestions were held back: the same `useState` one, `Java FileReader read
all bytes` and `C# HttpClient asynchronous download`. The last two name a
standard library class used without its package, which the check can't
tell from a name of your own, so it keeps them on the computer.

## Round 2: ranking

**Why the misses happened.** `stuckeval -replay` reruns a recorded run in
one process: the model's searches are the recorded ones, so every search
comes from the cache, and the model ranks live. It reproduced the run above
exactly, and sorts each miss of the first three by cause:

| Cause | Cases |
| --- | --- |
| No search found a fitting snippet | `py-argparse-subcommands` (the copied Fibonacci searches) |
| Found, but not among the 10 the model ranks | `go-json-strict` (16th) |
| Ranked, but placed low by the model | `py-sqlite-many` (2nd → 4th), `java-read-file` (1st → 4th), `jsx-react-load` (6th → 7th), `js-express-cors` (8th, left there) |

Before the model ranked, a fitting snippet was already in the first three
in 16 of 21 cases: the model's extra searches did most of the work (the
plain search: 10). Its ranking then helped the first place (8 → 10) but
cost one case in the first three.

**What was tried**, one change at a time on these 21 cases, with the
recorded searches:

| Change | hit@1 | hit@3 | Kept |
| --- | --- | --- | --- |
| As measured above | 10 | 15 | |
| Show the model each answer's votes, whether it was accepted, and a line of the author's words | 10 of 20 | 14 of 20 | no: no better, and once the model repeated itself until the server stopped it |
| **Fuse the model's order with the searches' order** (reciprocal rank fusion, equal weights) | **12** | **15** | **yes** |
| The same, with the model's order counting double | 10 | 15 | no |
| Merge the searches by agreement (rank fusion across searches) instead of by best score | 10 | 16 | no: moves cases both ways (the CORS answer 8th → 3rd, two firsts → third) and makes the order before ranking much worse (16 → 11) |

Fusion scores each of the 10 ranked snippets `1/(3 + place)` in the
model's order plus the same in the searches' order. To move one snippet
above another, the model has to be surer than the searches were the other
way; a tie keeps the searches' order (ties came up in 2 cases, and the
searches were right in both). Snippets the model leaves out keep only their
search score, so a strong search result the model ignores can still stay
near the top. It costs no time.

Not changed: ranking more than 10 (it would have caught `go-json-strict`,
16th, only at 20, and 20 candidates overflow Ollama's default 4,096-token
context), and the analysis prompt (fixed in round 1, not yet measured).
After these few tries, more tuning on 21 cases would be fitting to them.

**Held-out cases.** 8 more cases in
[scripts/stuckeval/heldout.go](../scripts/stuckeval/heldout.go) (Python 2,
JavaScript, TypeScript, Go, Java, Rust, C#), with what fits written down
before any change was tried, and not run while tuning. They measure whether
the change holds on code it wasn't tuned on.

**Live numbers: pending.** This computer used up Stack Exchange's 300
requests for the day on 11 December; more are available at about 19:40 UTC
on 12 December. Then both sets run live, before (commit 410027c) and after,
with the round-1 prompt fix in both: `stuckeval -set heldout` and
`-set dev`, with `-zaxis` pointing at each build.

## Which model

| Model | Download | |
| --- | --- | --- |
| `gemma3:4b` | 3.4 GB | measured here; the default |
| `qwen2.5-coder:7b` | 4.7 GB | a coding model; not measured here |
| `qwen2.5-coder:3b` | 1.9 GB | smaller, for less memory; not measured |

`ollama pull <name>` downloads one. `gemma3:4b-it-qat` (the
quantization-aware build of the same model) wasn't tried: on this
computer its download was incomplete. Larger models (`gemma3:12b`, 8.2 GB;
`qwen3-coder:30b`, 19 GB) don't fit a 6 GB GPU and would be slow on the
processor. `qwen3` models think before answering by default, which takes
time and may not fit the short answers zaxis allows (it then falls back to
the usual results); not measured.

## Limits

- 21 cases is few: one case is 5 points.
- The cases were written with the feature, so they're what it's for:
  vague questions about your own code. With a well-phrased question the
  plain search often finds the answer already.
- The pass criteria are patterns in the code: a right answer written
  another way counts as a miss, for every way of searching alike.
- One run each. At temperature 0, the model gave the same searches in 20
  of 22 cases across two runs.
- Stack Overflow changes; these results were cached on 11 December 2026.

## Run it yourself

```sh
go build -o bin/zaxis ./cmd/zaxis       # bin/zaxis.exe on Windows
ollama pull gemma3:4b
go run ./scripts/stuckeval -model gemma3:4b -out stuckeval.json
go run ./scripts/stuckeval -plans -model qwen2.5-coder:7b   # only how it reads each case, no network
go run ./scripts/stuckeval -replay stuckeval.json            # that run again from the cache, the model ranking live
go run ./scripts/stuckeval -set heldout -out heldout.json    # the held-out cases
```

A full run makes roughly 300 Stack Exchange requests the first time, a
day's worth without a key; a free
[Stack Apps key](https://stackapps.com/apps/oauth/register) in
`ZAXIS_STACKEXCHANGE_KEY` allows 10,000. Answers are cached for 7 days, so
trying another model mostly reads the cache. A case cut short by the limit
is left out of the totals and named, to run again with `-only`.
