import type { EnvVar } from "@/lib/api/v1/types/containers.ts";

export type Row = { id: number; name: string; secret: boolean; text: string };

let nextId = 0;

export const newRow = (): Row => ({ id: nextId++, name: "", secret: false, text: "" });

export function envRows(env: EnvVar[]): Row[] {
	return env.map((e) => ({
		id: nextId++,
		name: e.name,
		secret: !!e.secret,
		text: e.secret ?? e.value ?? "",
	}));
}

export function envVars(rows: Row[]): EnvVar[] {
	return rows.map((r) =>
		r.secret ? { name: r.name.trim(), secret: r.text } : { name: r.name.trim(), value: r.text }
	);
}

export function envComplete(rows: Row[]): boolean {
	return rows.every((r) => r.name.trim() !== "" && (!r.secret || !!r.text));
}
