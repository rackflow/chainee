# The console's looks

The rules come from [LLM UI Smells](https://gist.githubusercontent.com/birep/bb865b2799d3f86d55fde62d7911afbb/raw/04209d873644a6026f8483af1fb2ee0c49fab04e/LLM_UI_SMELLS.md).
The short version: every pixel is motivated by a state or an action, or it goes.

## What that means here

- **Colour marks an exception, never normality.** `Ready` is what a working thing
  looks like; it is not news. Green stays off the screen unless something is
  wrong — then orange or red, once, where it is wrong.
- **No badges for perpetual states.** A project is not "Active". It is Ready, or it
  is Pending/Error and that is worth saying.
- **No eyebrows, no slogans.** No `// 01 — OVERVIEW`, no "what you are a member of"
  under a heading. A heading that needs a subtitle was misnamed.
- **Copy is literal.** "No budget: nothing limits this project" beats "Take control
  of your spend". No Elevate, Unleash, Supercharge.
- **No explaining ourselves.** The footer and the splash talk about the person's
  work, not our architecture or our roadmap.
- **Spacing and type before containers.** A page of six identical cards is a
  container problem; a table, a rule and a heading separate things without boxes.
- **No dead promises.** A nav item for a screen that does not exist is removed, not
  stamped "soon".
- **Exceptional truth stays.** "No gateway is installed, so nothing counts" is not
  leakage: without it the page would be lying about a limit. It is phrased for the
  person, not for the operator.

## Known, not fixed

The project page is still six bordered cards. Spacing and type should separate them
and one area should be primary; that is a layout decision for when the page has more
than tables to hold.

## Applied so far

| was | now |
|---|---|
| green `Ready` on every row of every table | neutral text; orange/red only when not Ready |
| `Ready` badge in the project header | no badge; the phase shows in the state column |
| breadcrumb `what you are a member of` | gone |
| footer `identity from the directory, permissions from the cluster` | gone |
| `Administration` with a "soon" badge | removed until the screen exists |
| `Ready` in green | muted grey: working is what quiet looks like |
| `chainee-tutor · chat (chat)` | the session is shown only when the harness name does not already say it |
| address in its own column, wrapping mid-word | name over address, one column |
| a delete button announced as "Remove x" while it says "Sure?" | the label follows the state |
