// Unit tests for the notifier logic. No Matrix, no Pi: both are faked.
// Run: node --test 'extensions/matrix-notify/test/*.test.ts'

import assert from "node:assert/strict";
import { test } from "node:test";
import { createNotifier, lastAssistantText, MAX_LENGTH } from "../core.ts";

const ROOM = "!room:example.org";
const OWNER = "@you:example.org";
const SINCE = 1_000;

const TEAMMATE = "@teammate:example.org";

const BOT = "@bot:example.org";

function setup(owners: string[] = [], extra: Record<string, unknown> = {}) {
  const sent: string[] = [];
  const injected: { text: string; followUp: boolean }[] = [];
  const notifier = createNotifier({
    roomId: ROOM,
    owner: OWNER,
    owners,
    self: BOT,
    ...extra,
    since: SINCE,
    send: async (text) => {
      sent.push(text);
      return extra.sendId as string | undefined;
    },
    inject: (text, followUp) => injected.push({ text, followUp }),
    onError: (err) => {
      throw err;
    },
  });
  return { notifier, sent, injected };
}

function message(overrides: Record<string, unknown> = {}) {
  return {
    type: "m.room.message",
    sender: OWNER,
    origin_server_ts: SINCE + 1,
    content: { msgtype: "m.text", body: "yes, go on" },
    ...overrides,
  };
}

const assistant = (text: string) => ({ role: "assistant", content: [{ type: "text", text }] });

test("agent_end posts the last assistant message", async () => {
  const { notifier, sent } = setup();
  await notifier.onAgentEnd([
    { role: "user", content: "fix the tests" },
    assistant("Looking."),
    { role: "toolResult", content: [{ type: "text", text: "ok" }] },
    assistant("Tests fixed. Shall I commit?"),
  ]);
  assert.deepEqual(sent, ["Tests fixed. Shall I commit?"]);
});

test("agent_end after a failed run posts the error", async () => {
  const { notifier, sent } = setup();
  await notifier.onAgentEnd([
    assistant("Earlier answer."),
    { role: "user", content: "go on" },
    { role: "assistant", content: [], stopReason: "error", errorMessage: "403: Model access is disabled" },
  ]);
  assert.deepEqual(sent, ["Pi stopped with an error: 403: Model access is disabled"]);
});

test("agent_end after an error without message still reports it", async () => {
  const { notifier, sent } = setup();
  await notifier.onAgentEnd([{ role: "assistant", content: [], stopReason: "error" }]);
  assert.deepEqual(sent, ["Pi stopped with an error: unknown error"]);
});

test("agent_end without assistant text posts a fallback", async () => {
  const { notifier, sent } = setup();
  await notifier.onAgentEnd([{ role: "user", content: "hi" }]);
  assert.deepEqual(sent, ["Pi is waiting for input."]);
});

test("long messages are truncated", async () => {
  const { notifier, sent } = setup();
  await notifier.onAgentEnd([assistant("x".repeat(MAX_LENGTH + 10))]);
  assert.ok(sent[0].length <= MAX_LENGTH + 100);
  assert.match(sent[0], /truncated/);
});

test("owner message becomes input", () => {
  const { notifier, injected } = setup();
  notifier.onRoomMessage(ROOM, message());
  assert.deepEqual(injected, [{ text: "yes, go on", followUp: false }]);
});

test("owner message while Pi works is queued as a follow-up", () => {
  const { notifier, injected } = setup();
  notifier.onAgentStart();
  notifier.onRoomMessage(ROOM, message());
  assert.deepEqual(injected, [{ text: "yes, go on", followUp: true }]);
});

test("messages from others are ignored", () => {
  const { notifier, injected } = setup();
  notifier.onRoomMessage(ROOM, message({ sender: "@stranger:example.org" }));
  assert.deepEqual(injected, []);
});

test("messages in another room are ignored", () => {
  const { notifier, injected } = setup();
  notifier.onRoomMessage("!other:example.org", message());
  assert.deepEqual(injected, []);
});

test("messages older than the connection are ignored", () => {
  const { notifier, injected } = setup();
  notifier.onRoomMessage(ROOM, message({ origin_server_ts: SINCE - 1 }));
  assert.deepEqual(injected, []);
});

test("non-text messages are ignored", () => {
  const { notifier, injected } = setup();
  notifier.onRoomMessage(ROOM, message({ content: { msgtype: "m.image", body: "pic.png" } }));
  notifier.onRoomMessage(ROOM, message({ type: "m.reaction" }));
  assert.deepEqual(injected, []);
});

test("lastAssistantText accepts string content", () => {
  assert.equal(lastAssistantText([{ role: "assistant", content: "done" }]), "done");
});

test("a listed teammate can speak, an outsider cannot", () => {
  const { notifier, injected } = setup([TEAMMATE]);
  notifier.onRoomMessage(ROOM, message({ sender: TEAMMATE }));
  assert.equal(injected.length, 1);
  notifier.onRoomMessage(ROOM, message({ sender: "@stranger:example.org" }));
  assert.equal(injected.length, 1);
});

test("without a list only the owner can speak", () => {
  const { notifier, injected } = setup();
  notifier.onRoomMessage(ROOM, message({ sender: TEAMMATE }));
  assert.equal(injected.length, 0);
  notifier.onRoomMessage(ROOM, message({ sender: OWNER }));
  assert.equal(injected.length, 1);
});

// --- a quiet agent: speaks only when addressed, but keeps listening -----------

const quiet = (extra: Record<string, unknown> = {}) => setup([TEAMMATE], { addressOnly: true, ...extra });
const heard = (sender: string, body: string, more: Record<string, unknown> = {}) =>
  message({ sender, content: { msgtype: "m.text", body, ...more } });

test("addressOnly: an unaddressed message is not answered", () => {
  const { notifier, injected } = quiet();
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, "should we use postgres or sqlite?"));
  assert.equal(injected.length, 0);
});

test("addressOnly: a mention is answered, with the unheard room as context", () => {
  const { notifier, injected } = quiet();
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, "postgres or sqlite?"));
  notifier.onRoomMessage(ROOM, heard(OWNER, "good question"));
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, "bot, what do you think?", {
    "m.mentions": { user_ids: [BOT] },
  }));
  assert.equal(injected.length, 1);
  assert.match(injected[0].text, /what do you think/);
  assert.match(injected[0].text, /postgres or sqlite/);
  assert.match(injected[0].text, /good question/);
});

test("addressOnly: a mention in the body counts", () => {
  const { notifier, injected } = quiet();
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, `${BOT} can you confirm?`));
  assert.equal(injected.length, 1);
});

test("addressOnly: a reply to the agent is not a mention", async () => {
  const { notifier, injected } = quiet({ sendId: "$evt-1" });
  await notifier.onAgentEnd([{ role: "assistant", content: "use postgres" }]);
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, "why?", {
    "m.relates_to": { "m.in_reply_to": { event_id: "$evt-1" } },
  }));
  assert.equal(injected.length, 0, "threading into the agent must not wake it");
});

test("addressOnly: an empty m.mentions is not a mention", () => {
  const { notifier, injected } = quiet();
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, "just talking", { "m.mentions": { user_ids: [] } }));
  assert.equal(injected.length, 0);
});

test("addressOnly: mentioning someone else is not a mention of the agent", () => {
  const { notifier, injected } = quiet();
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, "hey", { "m.mentions": { user_ids: ["@other:example.org"] } }));
  assert.equal(injected.length, 0);
});

test("addressOnly: context is consumed once, not repeated", () => {
  const { notifier, injected } = quiet();
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, "first topic"));
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, `${BOT} hello`));
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, `${BOT} again`));
  assert.equal(injected.length, 2);
  assert.match(injected[0].text, /first topic/);
  assert.doesNotMatch(injected[1].text, /first topic/);
});

test("addressOnly: context is bounded", () => {
  const { notifier, injected } = quiet({ contextLimit: 2 });
  for (let i = 0; i < 10; i++) notifier.onRoomMessage(ROOM, heard(TEAMMATE, `m${i}`));
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, `${BOT} summary?`));
  const text = injected[0].text;
  assert.match(text, /m9/);
  assert.doesNotMatch(text, /m0/);
});

test("addressOnly: the agent never answers itself", () => {
  const { notifier, injected } = quiet();
  notifier.onRoomMessage(ROOM, heard(BOT, `${BOT} I am thinking aloud`));
  assert.equal(injected.length, 0);
});

// --- a person types the name, not the id -------------------------------------

test("addressOnly: the local part as a word counts as a mention", () => {
  const { notifier, injected } = quiet();
  // exactly what a client without m.mentions sends
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, "bot: can you check this?"));
  assert.equal(injected.length, 1);
});

test("addressOnly: the @-prefixed local part counts", () => {
  const { notifier, injected } = quiet();
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, "@bot what changed?"));
  assert.equal(injected.length, 1);
});

test("addressOnly: a word containing the name does not count", () => {
  const { notifier, injected } = quiet();
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, "the bottery is a different thing"));
  notifier.onRoomMessage(ROOM, heard(TEAMMATE, "notbot: no"));
  assert.equal(injected.length, 0);
});
