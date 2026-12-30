# tes: Analysen, Messungen und Pläne

The main page is [../README.md](../README.md), in English. This directory holds
the German working notes: one file per question, with dates, measurements and
the limits that were found. They were written while the tool was built and are
deliberately unpolished - they are evidence, not a manual.

Notes on reading them:

- Paths are normalized for publication: `<repo>` is this repository,
  `<workspace>` the larger workspace it grew in, `<distro>` the WSL
  distribution, `<user>` the Windows account, `<test workbook>` the spreadsheet
  used for measurements, `~/.cache/tes/` the local measurement folder. Numbers
  and findings are unchanged.
- "Martin" is the author and the user the tool is built for. The notes speak of
  him in the third person.
- Ticket ids (`tes-xxx`) point at the local ticket collection. They show the
  order of the work; nothing here depends on reading them.

## Handbuch

- [handbuch.md](handbuch.md) - the German full manual: every command, every
  measured behaviour, the limits. This was the README until December 2026.

## Messungen und Analysen

- [messmatrix-2026-11-12.md](messmatrix-2026-11-12.md) - which action raises
  which window, measured per pattern and per program.
- [edge-messung-2026-11-15.md](edge-messung-2026-11-15.md) - Edge and Electron:
  same window class as Chrome, but a fresh window has no page content.
- [code-review-2026-11-16.md](code-review-2026-11-16.md) - speed and accuracy
  review with file and line references, and the recommendations that followed.
- [review-lehren-2026-12-29.md](review-lehren-2026-12-29.md) - what the 82-patch
  review stack fixed and why, plus the transferable lessons behind the fixes.
- [gui-lehren-2026-12-30.md](gui-lehren-2026-12-30.md) - what the 5-patch GUI
  stack changed: scroll bars, silent 30000-character limit, set/append/title,
  focus without stealing, multi-select lists.
- [agent-desktop-bestand-2026-11-13.md](agent-desktop-bestand-2026-11-13.md) -
  inventory of agent-desktop (Rust), the closest foreign tool.
- [agent-desktop-lehren-2026-11-13.md](agent-desktop-lehren-2026-11-13.md) -
  which of its ideas were worth taking, and which were not.
- [aufzeichnung-stufe-c.md](aufzeichnung-stufe-c.md) - what recording may store
  and what it never stores (privacy scope, decided before building).
- [remote-desktop-protokoll-2026-11-13.md](remote-desktop-protokoll-2026-11-13.md)
  - reaching a foreign desktop: host, protocol, traps.
- [remote-screenreader-2026-11-13.md](remote-screenreader-2026-11-13.md) - a
  foreign desktop as a speech output: the event vocabulary that is missing.
- [plan-pipe-client-2026-11-16.md](plan-pipe-client-2026-11-16.md) - the pipe
  clients for Playwright's Firefox and WebKit, with decision gates.
- [planner-auftrag-browser-einbetten.md](planner-auftrag-browser-einbetten.md) -
  the brief for embedding a Playwright browser into a walk window.
- [planner-auftrag-walk-kindfenster.md](planner-auftrag-walk-kindfenster.md) -
  the narrow question: what does walk do with a foreign child window.
- [plan-hintergrund-steuerung-2026-11-12.md](plan-hintergrund-steuerung-2026-11-12.md)
  - the GUI in front, Word, Excel and the browser behind it.
- [umsetzungsplan-lehren-2026-11-13.md](umsetzungsplan-lehren-2026-11-13.md) -
  the eight phases that turned the lessons into code.
- [entscheidungen-2026-11-15.txt](entscheidungen-2026-11-15.txt) - the open
  questions of that day and their answers.

## Übergaben und Journals

- [handoff-2026-11-14.md](handoff-2026-11-14.md) and
  [handoff-2026-11-15.md](handoff-2026-11-15.md) - state, commits and traps at
  the end of a session.
- [journal/2026-11-12-hintergrundsteuerung-handoff.md](journal/2026-11-12-hintergrundsteuerung-handoff.md)
  and [journal/2026-11-15-phase8-handoff.md](journal/2026-11-15-phase8-handoff.md)
  - the longer running account behind those handoffs.

## Pläne

- [../PLAN.md](../PLAN.md) - the decision log: what was decided, with the
  measurement behind it, and what is deliberately not built.
- [../planner-recommendations.md](../planner-recommendations.md) - embedding a
  Playwright browser: three candidates, costs, risks, order.
- [../plans/browser-einbetten-chromium.md](../plans/browser-einbetten-chromium.md)
  - way 1, Playwright Chromium, the recommended first path.
- [../plans/browser-einbetten-firefox.md](../plans/browser-einbetten-firefox.md)
  - way 2, Firefox, only after three hard pre-tests.
- [../plans/browser-einbetten-webkit.md](../plans/browser-einbetten-webkit.md) -
  way 3, WebKit, an exclusion probe before any build.
- [../plans/remoting-empfehlungen-2026-11-16.md](../plans/remoting-empfehlungen-2026-11-16.md)
  - tes as the carrier of a remote screen reader.

## Sonstiges

- [../scripts/](../scripts) - build script, probe windows and comparison
  helpers. `build-tes.sh` is the canonical build.
- [../NOTICE](../NOTICE) - dependencies with versions and copyright lines.
