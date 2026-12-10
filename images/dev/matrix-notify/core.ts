// Notifier logic for matrix-notify, free of Pi and Matrix so it can be unit-tested.
//
// - When Pi's run ends (it waits for input), post its last assistant message,
//   or the error if the run failed (for example the model provider refused it).
// - When the owner writes in the bot's room, turn the text into Pi's next input.
//   While Pi works, the input is queued as a follow-up instead of interrupting.
// - When `addressOnly` is set, the agent listens to the room but speaks only when
//   mentioned. Everything else is kept as context for the next time it is
//   mentioned, so a tutor knows what was discussed without interrupting it.
// Everything else is ignored: other rooms, other senders, non-text events and
// events older than the connection (replayed by the initial sync).

export const MAX_LENGTH = 4000;
const FALLBACK = "Pi is waiting for input.";

type Part = { type: string; text?: string };
export type AgentMessage = {
  role: string;
  content: string | Part[];
  stopReason?: string;
  errorMessage?: string;
};
export type RoomEvent = {
  type?: string;
  sender?: string;
  origin_server_ts?: number;
  event_id?: string;
  content?: {
    msgtype?: string;
    body?: unknown;
    "m.mentions"?: { user_ids?: string[] };
    "m.relates_to"?: { "m.in_reply_to"?: { event_id?: string } };
  };
};

export type Deps = {
  roomId: string;
  owner: string;
  /** Additional people allowed to speak to the agent; owner first. */
  owners?: string[];
  since: number;
  /** The bot's own id, so a mention of it can be recognised. */
  self?: string;
  /** Speak only when mentioned; otherwise keep the room as context. */
  addressOnly?: boolean;
  /** How many unaddressed messages to keep as context. */
  contextLimit?: number;
  send: (text: string) => Promise<string | void>;
  inject: (text: string, followUp: boolean) => void | Promise<unknown>;
  onError: (err: Error) => void;
};

export function lastAssistantText(messages: AgentMessage[]): string | null {
  for (let i = messages.length - 1; i >= 0; i--) {
    const m = messages[i];
    if (m.role !== "assistant") continue;
    const text = typeof m.content === "string"
      ? m.content
      : m.content.filter((p) => p.type === "text" && p.text).map((p) => p.text).join("\n");
    if (text.trim()) return text.trim();
  }
  return null;
}

/** The text to post when a run ends: the error if the last reply failed, else its text. */
export function notice(messages: AgentMessage[]): string {
  const last = messages.findLast((m) => m.role === "assistant");
  if (last?.stopReason === "error") {
    return `Pi stopped with an error: ${last.errorMessage?.trim() || "unknown error"}`;
  }
  return lastAssistantText(messages) ?? FALLBACK;
}

function truncate(text: string): string {
  if (text.length <= MAX_LENGTH) return text;
  return `${text.slice(0, MAX_LENGTH)}\n\n… (truncated, see the tmux session)`;
}

/** Whether a message names the agent: m.mentions, or its id written in the text. */
export function mentions(event: RoomEvent, self?: string): boolean {
  if (!self) return false;
  const ids = event.content?.["m.mentions"]?.user_ids ?? [];
  if (ids.includes(self)) return true;
  const body = event.content?.body;
  if (typeof body !== "string") return false;
  if (body.includes(self)) return true;

  // A person types the agent's name, not its full id. Clients that do not build
  // m.mentions send "discuss-bot: ..." and nothing else, so the local part has to
  // count — as a whole token, so that a word merely containing it does not.
  const local = self.replace(/^@/, "").split(":")[0];
  if (!local) return false;
  return body.split(/[^A-Za-z0-9._@-]+/).some((t) => t === local || t === "@" + local);
}

export function createNotifier(deps: Deps) {
  // a project room has several people in it; the owner alone is the one-person
  // case, and the list is the general one
  const allowed = (sender?: string): boolean =>
    typeof sender === "string" &&
    (sender === deps.owner || (deps.owners ?? []).includes(sender));
  let busy = false;
  // the room as heard but not answered: handed to Pi as context the next time it
  // is addressed, so a quiet agent is not an ignorant one
  const context: string[] = [];
  const limit = deps.contextLimit ?? 12;
  return {
    onAgentStart(): void {
      busy = true;
    },

    async onAgentEnd(messages: AgentMessage[]): Promise<void> {
      busy = false;
      try {
        await deps.send(truncate(notice(messages)));
      } catch (err) {
        deps.onError(err instanceof Error ? err : new Error(String(err)));
      }
    },

    onRoomMessage(roomId: string, event: RoomEvent): void {
      if (roomId !== deps.roomId) return;
      const body = event.content?.body;
      if (event.type !== "m.room.message" || event.content?.msgtype !== "m.text") return;
      if ((event.origin_server_ts ?? 0) < deps.since) return;
      if (typeof body !== "string" || !body.trim()) return;

      // the agent's own messages are echoed back by the sync: never act on them
      if (event.sender === deps.self) return;
      if (!allowed(event.sender)) return;

      if (!deps.addressOnly) {
        deps.inject(body.trim(), busy);
        return;
      }

      // a mention, nothing else. Replying to the agent is a conversation, not an
      // address: in a busy room it would wake the agent for every follow-up
      // between other people.
      if (!mentions(event, deps.self)) {
        // keep it, do not answer it: the next addressed turn gets this as context
        context.push(`${event.sender}: ${body.trim()}`);
        if (context.length > limit) context.shift();
        return;
      }
      if (context.length) {
        const backlog = context.splice(0).join("\n");
        deps.inject(
          `${body.trim()}\n\n---\nWhat was said in the room while you were not addressed:\n${backlog}`,
          busy,
        );
        return;
      }
      deps.inject(body.trim(), busy);
    },
  };
}
