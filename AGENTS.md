# AGENTS.md

[README.md](README.md) describes the program, the [supported Braumeister](README.md#compatibility), installation, [configuration](README.md#configuration) and [build and tests](README.md#build). This file adds what you need to change the code.

Read [docs/DEVICE-PROTOCOL.md](docs/DEVICE-PROTOCOL.md) before changing how messages of the Braumeister are read or written, and [docs/openapi.json](docs/openapi.json) before changing the HTTP API.

## Commands

Run these in addition to the tests of the README:

```bash
golangci-lint run ./...
npx @redocly/cli@2.99.0 lint docs/openapi.json
reuse lint
```

Build again after a change in `web/`: the program embeds it.

Run a second instance beside the one in use:

```bash
BRAUCTRL_PORT=18080 BRAUCTRL_DEVICE_PORT=18081 BRAUCTRL_DNS=0 BRAUCTRL_DATA_DIR=/tmp/brauctrl-test go run ./cmd/brauctrl -debug
```

## Key Presses

For a test on a real Braumeister, a build with the tag debugkeys lets this computer press its keys. Other builds contain none of it.

```bash
go build -tags debugkeys -o /tmp/brauctrl-keys ./cmd/brauctrl
curl -X POST http://localhost:8080/api/debug/devices/ID/keys/4
go test -tags debugkeys ./...
```

The ID is in GET /api/state. A press goes out with the next answer and is dropped after 10 s without a message. Read the state after each press before the next one: the Braumeister may not act on a press.

## Architecture

A message of the Braumeister goes from `internal/devsrv` through `internal/protocol` to `internal/engine`; `internal/web` passes what the engine reports to the open pages as server-sent events. The answer to a message carries the next command, at most one.

## Code

- Use only the Go standard library and plain browser APIs, without a build step. Use Node for the page tests only.
- Fix a problem where its cause is: a problem of the service goes into the service files, not into the program.
- Write short comments that say why.
- Read and write only the current format of the data files. Ask before changing a format: the maintainer decides whether existing files still have to be read.

## Testing

- Add a test with a new feature. For a fixed bug, add a test that fails without the fix.
- Write tests that need no Braumeister, use their own ports and directories and set the engine's clock instead of waiting.
- After a change of the states the engine produces, run `go test ./internal/engine -run WebFixtures -update` and read the difference: the page tests run `app.js` with these states.
- To see what the firmware does, try it with the virtual Braumeister linked under [Compatibility](README.md#compatibility), in each firmware version named there. Its timing and its kettle differ from the real ones.
- Look at a change of the page in a browser, at the width of a phone and of a desktop.

## Texts

- Write visible texts in English with US spelling, for brewers rather than developers, and translate them in `web/locales`.
- Use short technical language with brewing terms, in German as in Kunze and Narziß: Istwert, Sollwert, Abläutern, Würzekochen, Hopfengabe.
- Use one word for one thing. Say "Braumeister", not "device"; in German, the user confirms (bestätigen) at the Braumeister.
- In a new message, say what happened and what to do, and leave out explanations and raw errors of the browser.
- Write contains, has or stores instead of "holds". Separate values with words, commas or layout, not with a middle dot.
- Put a space between number and unit: 55 °C, 40 min.
- Write English headings and dialog titles in Title Case.

## Web Page

- Keep the page a display. The Braumeister is operated at its keys; write nothing to it except the recipe list.
- Show what needs attention in the band below the header for as long as it is so. Add no notice that has to be clicked away.
- Style controls compact and square, in the blue color scheme, light and dark, with Roboto Slab headings.
- Make every view work on a phone and on a desktop, also as a passive display without touch.

## Documents

- Record every new finding about messages, values or behavior in `docs/DEVICE-PROTOCOL.md`, in plain text without bold or inline code.
- Write that document for the author of any server: what the Braumeister sends, shows and accepts, and what a reply needs for it to work. Every sentence there is true whether or not brauctrl exists. What brauctrl makes of a message, such as an alarm, two signals counted as one or a time limit, goes into a code comment, or into `docs/openapi.json` when a client sees it.
- Keep `docs/openapi.json` detailed enough to write a client from it.
- Keep `README.md` short and written for users: one line per feature, no backticks or highlighting, commands as indented blocks, other documents as links, all prerequisites before the steps. Keep its Unofficial and Safety paragraphs.
- Write short headings in Title Case: "Endpoints", not "Endpoint Reference". Write technically, without colloquial wording or filler.

## Commits

- Make one commit per topic, with its tests, translations and the documents it affects, including `docs/screenshot.png` for a visible change. Each commit builds and passes the tests.
- Write an imperative subject in sentence case without a period, such as `Trim the temperature history while running`. Add a body of one or two sentences only when the subject does not show the reason.
- Describe the change only, without `Co-Authored-By` or other trailers.

## Boundaries

### Ask First

- Anything that starts, stops or continues a brew program, or switches pump or heater, on a real Braumeister. A yes counts for that one action.
- A recipe transfer to a real Braumeister: it replaces the list there.
- A feature that was not asked for, and changing or removing one that exists. A feature is something the user of brauctrl notices.

### Never

- Commit captures, logs, the data directory, firmware files, build output or credential values, also not encoded. Examples use made-up Braumeister IDs and addresses.
- Add a login, tokens, certificates, allow lists, or a setting for something the program can find out itself.
- Add test tools to a normal build or to the README.
- Restart the server while a brew program runs.
