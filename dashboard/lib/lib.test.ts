// Run with: node --test lib/lib.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";
import { groupSessions, type SessionRow } from "./sessions.ts";

test("a session's types share one entry", () => {
	const row = (session_id: string, session_name: string, lap_count: number) =>
		({ session_id, session_name, lap_count }) as SessionRow;
	const got = groupSessions([
		row("1", "RACE", 24),
		row("2", "RACE", 9),
		row("1", "QUALIFY", 2),
	]);
	assert.deepEqual(
		got.map((s) => [s.session_id, s.laps]),
		[
			["1", { RACE: 24, QUALIFY: 2 }],
			["2", { RACE: 9 }],
		],
	);
});
