// Run with: node --test lib/lib.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";
import { formatChannel, shownGear } from "./chartConfigs.ts";
import {
	breakAtJumps,
	type ComparedPoint,
	compareLaps,
} from "./compareLaps.ts";
import { sectorTicks } from "./sectorTicks.ts";
import { groupSessions, type SessionRow } from "./sessions.ts";
import type { TelemetryDataPoint } from "./types.ts";

const lap = (seconds: number, startTime: number, speed: number) =>
	Array.from({ length: 101 }, (_, i) => ({
		LapDistPct: i,
		sessionTime: startTime + (seconds * i) / 100,
		Speed: speed,
	})) as TelemetryDataPoint[];

test("gap grows to the difference between the lap times", () => {
	const out = compareLaps(lap(102, 500, 90), lap(100, 0, 100));
	assert.equal(out[0].Gap, 0);
	assert.ok(Math.abs((out[50].Gap ?? 0) - 1) < 1e-9);
	assert.ok(Math.abs((out[100].Gap ?? 0) - 2) < 1e-9);
	assert.equal(out[50].Speed, 90);
	assert.equal(out[50].Compare?.Speed, 100);
});

test("ticks on the wrong side of the line are left out", () => {
	const stray = (LapDistPct: number, sessionTime: number) =>
		({ LapDistPct, sessionTime, Speed: 1 }) as TelemetryDataPoint;
	const messy = [stray(99.9, 499.9), ...lap(102, 500, 90), stray(0.1, 602.1)];
	const out: ComparedPoint[] = compareLaps(messy, messy);
	assert.equal(out.length, messy.length);
	assert.equal(out[0].Gap, undefined);
	assert.equal(out.at(-1)?.Gap, undefined);
	assert.ok(out.slice(1, -1).every((p) => Math.abs(p.Gap ?? 1) < 1e-9));
});

test("a partial lap is compared only where both laps have data", () => {
	const out = compareLaps(lap(102, 500, 90), lap(100, 0, 100).slice(40, 61));
	assert.equal(out[39].Gap, undefined);
	assert.equal(out[40].Gap, 0);
	assert.equal(out[61].Gap, undefined);
});

test("a lap reset to the pits ends where the car stopped driving", () => {
	const full = lap(100, 0, 100);
	const inPits = { LapDistPct: 94, sessionTime: 517, Speed: 0 };
	const reset = [
		...lap(102, 500, 90).slice(0, 17),
		inPits,
		inPits,
	] as TelemetryDataPoint[];

	const fullVsReset = compareLaps(full, reset);
	assert.equal(fullVsReset[16].Compare?.Speed, 90);
	assert.ok(fullVsReset.slice(17).every((p) => p.Compare === undefined));

	const resetVsFull = compareLaps(reset, full);
	assert.ok(resetVsFull.slice(17).every((p) => p.Gap === undefined));

	assert.deepEqual(
		breakAtJumps(reset).map((p) => p.Speed),
		[...Array(17).fill(90), undefined, 0],
	);
});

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

test("a tick keeps its own sector start when an earlier sector was not driven", () => {
	const points = lap(100, 0, 100)
		.map((p) => ({ ...p, Lat: 52, Lon: p.LapDistPct / 1000 }))
		.filter((p) => p.LapDistPct < 20 || p.LapDistPct > 50);
	assert.deepEqual(
		sectorTicks(points, [0, 0.35, 0.7]).map((t) => t.startPct),
		[0, 0.7],
	);
});

test("a shift through neutral keeps the gear, a stopped car shows neutral", () => {
	assert.equal(shownGear(0, 60, 4), 4);
	assert.equal(shownGear(0, 0, 1), 0);
	assert.equal(shownGear(-1, 60, 1), -1);
});

test("readout values", () => {
	assert.equal(formatChannel("SteeringWheelAngle", -29.4), "29 R");
	assert.equal(formatChannel("SteeringWheelAngle", 0.2), "0");
	assert.equal(formatChannel("Gap", 0.861), "+0.86 slower");
	assert.equal(formatChannel("Gear", 0), "N");
	assert.equal(formatChannel("Speed", undefined), "—");
});
