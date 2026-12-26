import type { TelemetryDataPoint } from "./types";

const COMPARED = [
	"Speed",
	"Throttle",
	"Brake",
	"Gear",
	"RPM",
	"SteeringWheelAngle",
] as const;

export type ComparedPoint = TelemetryDataPoint & {
	/** The other lap's channels at this point's LapDistPct. */
	Compare?: Pick<TelemetryDataPoint, (typeof COMPARED)[number]>;
	/** Seconds this lap is behind (+) or ahead of (-) the other one. */
	Gap?: number;
};

/** Percent of a lap no car covers between two ticks: it was towed or reset to the pits, or crossed the line. */
export const JUMP_PCT = 1;

function isJump(a: TelemetryDataPoint, b: TelemetryDataPoint): boolean {
	return Math.abs(b.LapDistPct - a.LapDistPct) > JUMP_PCT;
}

/** Blanks the channels where the car jumped, so charts don't draw a line across track it never drove. */
export function breakAtJumps(points: ComparedPoint[]): ComparedPoint[] {
	const blank = Object.fromEntries(COMPARED.map((key) => [key, undefined]));
	return points.map((p, i) =>
		i > 0 && isJump(points[i - 1], p) ? { ...p, ...blank } : p,
	);
}

/**
 * Index range of the lap proper. The first and last ticks can still sit on the
 * other side of the line, which shows up as LapDistPct wrapping from 100 to 0.
 * Any other jump is a tow or reset to the pits, which ends the driven part.
 */
function lapRange(points: TelemetryDataPoint[]): [number, number] {
	let start = 0;
	let end = points.length;
	for (let i = 1; i < points.length; i++) {
		if (!isJump(points[i - 1], points[i])) continue;
		const wrapped = points[i - 1].LapDistPct - points[i].LapDistPct > 50;
		if (wrapped && i < points.length / 2) start = i;
		else {
			end = i;
			break;
		}
	}
	return [start, end];
}

/** Adds the other lap's channels and the time gap to each point of a lap, matched by track position. */
export function compareLaps(
	lap: TelemetryDataPoint[],
	other: TelemetryDataPoint[],
): ComparedPoint[] {
	// Keep only forward progress, so every position has exactly one time.
	const ref: TelemetryDataPoint[] = [];
	for (const p of other.slice(...lapRange(other))) {
		if (!ref.length || p.LapDistPct > ref[ref.length - 1].LapDistPct) {
			ref.push(p);
		}
	}
	if (ref.length < 2) return lap;

	const at = (pct: number) => {
		if (pct < ref[0].LapDistPct || pct > ref[ref.length - 1].LapDistPct) {
			return null;
		}
		let lo = 0;
		let hi = ref.length - 1;
		while (hi - lo > 1) {
			const mid = (lo + hi) >> 1;
			if (ref[mid].LapDistPct <= pct) lo = mid;
			else hi = mid;
		}
		const a = ref[lo];
		const b = ref[hi];
		const t = (pct - a.LapDistPct) / (b.LapDistPct - a.LapDistPct);
		return {
			nearest: t < 0.5 ? a : b,
			time: a.sessionTime + (b.sessionTime - a.sessionTime) * t,
		};
	};

	const [start, end] = lapRange(lap);
	// The gap counts from the first position both laps cover.
	let offset: number | undefined;
	return lap.map((p, i) => {
		const match = i >= start && i < end ? at(p.LapDistPct) : null;
		if (!match) return p;
		const difference = p.sessionTime - match.time;
		offset ??= difference;
		const Compare = {} as NonNullable<ComparedPoint["Compare"]>;
		for (const key of COMPARED) Compare[key] = match.nearest[key];
		return { ...p, Compare, Gap: difference - offset };
	});
}
