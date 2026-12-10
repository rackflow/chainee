// matrix-notify: a Pi extension that talks to the owner through the project's Matrix bot.
//
// It posts Pi's last message to the bot's room when Pi waits for input, and turns
// the owner's replies in that room into Pi's next input. See docs/adr/0005-matrix-chat.md.
//
// It is inert unless PI_DOCKER_BOT_DIR is set. pi-docker --matrix sets it and mounts
// the bot directory there. The directory holds:
//   account.json       homeserver, access token, room ID, owner (written by pi-docker)
//   matrix-sync.json   sync state (written here)
//   matrix-crypto/     end-to-end encryption keys, SQLite (written here)
//   matrix-notify.log  Matrix SDK warnings and errors, kept out of Pi's terminal

import { appendFileSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { LogService, MatrixClient, RustSdkCryptoStorageProvider, SimpleFsStorageProvider } from "matrix-bot-sdk";
import { createNotifier } from "./core.ts";

const SQLITE = 0; // RustSdkCryptoStoreType.Sqlite

type Account = {
  homeserver: string; access_token: string; room_id: string;
  owner: string; user_id: string;
  /** Comma-separated list of everyone allowed to speak; owner is the first. */
  owners?: string;
  /** "true" makes the agent speak only when mentioned or replied to. */
  address_only?: string;
};

function readAccount(dir: string): Account {
  const account = JSON.parse(readFileSync(join(dir, "account.json"), "utf8"));
  for (const key of ["homeserver", "access_token", "room_id", "owner", "user_id"]) {
    if (typeof account[key] !== "string") throw new Error(`account.json lacks ${key}; run pi-docker --matrix`);
  }
  return account;
}

function fileLogger(path: string) {
  const write = (level: string) => (module: string, ...args: unknown[]) => {
    const text = args.map((a) => (typeof a === "string" ? a : a instanceof Error ? a.message : JSON.stringify(a)));
    try {
      appendFileSync(path, `${new Date().toISOString()} ${level} [${module}] ${text.join(" ")}\n`);
    } catch {
      // Logging must never break Pi.
    }
  };
  const ignore = () => {};
  return { info: ignore, debug: ignore, trace: ignore, warn: write("WARN"), error: write("ERROR") };
}

// biome-ignore lint: Pi's ExtensionAPI type is not a dependency of this package.
export default function matrixNotify(pi: any): void {
  const dir = process.env.PI_DOCKER_BOT_DIR;
  if (!dir) return;

  let account: Account;
  try {
    account = readAccount(dir);
  } catch (err) {
    const message = `matrix-notify: cannot read ${join(dir, "account.json")}: ${(err as Error).message}`;
    pi.on("session_start", (_event: unknown, ctx: any) => ctx.ui.notify(message, "error"));
    return;
  }

  LogService.setLogger(fileLogger(join(dir, "matrix-notify.log")));
  const client = new MatrixClient(
    account.homeserver,
    account.access_token,
    new SimpleFsStorageProvider(join(dir, "matrix-sync.json")),
    new RustSdkCryptoStorageProvider(join(dir, "matrix-crypto"), SQLITE),
  );

  let ui: any;
  const owners = (account.owners ?? "")
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
  const notifier = createNotifier({
    roomId: account.room_id,
    owner: account.owner,
    owners,
    self: account.user_id,
    addressOnly: account.address_only === "true",
    since: Date.now(),
    // the event id matters: a reply to it is how someone addresses the agent
    // without typing a mention
    send: async (text) => client.sendText(account.room_id, text),
    // Pi 0.99 returns a promise here (0.87 returned nothing): report a refused injection.
    inject: (text, followUp) =>
      Promise.resolve(pi.sendUserMessage(text, followUp ? { deliverAs: "followUp" } : undefined)).catch((err: Error) =>
        ui?.notify(`matrix-notify: cannot pass the Matrix message to Pi: ${err.message}`, "error"),
      ),
    onError: (err) => ui?.notify(`matrix-notify: ${err.message}`, "error"),
  });

  client.on("room.message", (roomId: string, event: any) => notifier.onRoomMessage(roomId, event));

  pi.on("session_start", async (_event: unknown, ctx: any) => {
    ui = ctx.ui;
    try {
      await client.start();
      ui.notify(`Matrix: ${account.user_id} listening`, "info");
    } catch (err) {
      ui.notify(`matrix-notify: cannot connect to ${account.homeserver}: ${(err as Error).message}`, "error");
    }
  });
  pi.on("agent_start", () => notifier.onAgentStart());
  pi.on("agent_end", (event: { messages: any[] }) => notifier.onAgentEnd(event.messages));
  pi.on("session_shutdown", () => client.stop());
}
