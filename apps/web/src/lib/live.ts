// What the plane pushes over the WebSocket, and what the dashboard changed
// itself before the plane said so.
import { useSyncExternalStore } from "react";
import ReconnectingWebSocket from "reconnecting-websocket";

import { tokenStore } from "@/lib/api/client.ts";
import type { Container } from "@/lib/api/v1/types/index.ts";

export type Metrics = {
	at: string;
	cpu_percent: number;
	mem_percent: number;
	disk_used: number;
	disk_total: number;
};

type State = {
	patches: Record<string, string>;
	deleted: ReadonlySet<string>;
	metrics: Metrics | null;
	history: Metrics[];
};

const empty: State = { patches: {}, deleted: new Set(), metrics: null, history: [] };

let state = empty;
const watchers = new Set<() => void>();
const listeners = new Map<string, Set<(payload: never) => void>>();
let socket: ReconnectingWebSocket | null = null;

function change(next: Partial<State>) {
	state = { ...state, ...next };
	for (const watcher of watchers) watcher();
}

// The plane repeats its measurements to every new connection.
function measured(sample: Metrics) {
	if (state.history.some((s) => s.at === sample.at)) return;
	const history = [...state.history, sample]
		.sort((a, b) => Date.parse(a.at) - Date.parse(b.at))
		.slice(-60);
	change({ history, metrics: history.at(-1) });
}

function subscribe(watcher: () => void) {
	watchers.add(watcher);
	return () => void watchers.delete(watcher);
}

export const useLive = () => useSyncExternalStore(subscribe, () => state);

export const live = {
	on<T>(type: string, listener: (payload: T) => void): () => void {
		const of = listeners.get(type) ?? new Set();
		listeners.set(type, of.add(listener));
		return () => void of.delete(listener);
	},
	emit(type: string, payload: unknown) {
		if (type === "system.metrics") measured(payload as Metrics);
		if (type === "container.updated") {
			const { id, status } = payload as { id: string; status: string };
			live.patch(id, status);
		}
		if (type === "container.deleted") live.remove((payload as { id: string }).id);
		for (const listener of listeners.get(type) ?? []) listener(payload as never);
	},
	patch(id: string, status: string) {
		change({ patches: { ...state.patches, [id]: status } });
	},
	remove(id: string) {
		change({ deleted: new Set([...state.deleted, id]) });
	},
	connect() {
		const token = tokenStore.get();
		if (socket || !token) return;
		const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
		socket = new ReconnectingWebSocket(
			`${protocol}//${window.location.host}/api/v1/ws?token=${encodeURIComponent(token)}`,
			[],
			{ reconnectionDelayGrowFactor: 1.3, minReconnectionDelay: 1000, maxReconnectionDelay: 30000 }
		);
		socket.addEventListener("open", () =>
			socket?.send(JSON.stringify({ type: "subscribe", topics: ["*"] }))
		);
		socket.addEventListener("message", (e: MessageEvent<string>) => {
			try {
				const event = JSON.parse(e.data) as { type: string; payload: unknown };
				live.emit(event.type, event.payload);
			} catch {
				// Not an event of the plane.
			}
		});
	},
	disconnect() {
		socket?.close();
		socket = null;
		change(empty);
	},
};

// The containers as they are now: pushed changes win over the loaded list.
export function current(containers: Container[], { patches, deleted }: State): Container[] {
	return containers
		.filter((c) => !deleted.has(c.id))
		.map((c) => (patches[c.id] ? { ...c, status: patches[c.id] as Container["status"] } : c));
}
