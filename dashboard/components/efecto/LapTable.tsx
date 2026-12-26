import { formatLapTime } from "../../lib/format";
import type { SessionType } from "../../lib/sessions";
import type { LapSummary } from "../../lib/types";
import { cn } from "../../lib/utils";
import { Bar } from "./Skeleton";

/** `laps` is undefined while loading. */
interface LapTableProps {
	laps: LapSummary[] | undefined;
	failed: boolean;
	type: SessionType;
	currentLapId: number;
	onLapChange: (lapId: number) => void;
}

const CELL = "px-4 py-1.5 whitespace-nowrap";
const HEADINGS = [
	"Lap",
	"Time",
	"Gap to best",
	"Fuel used (L)",
	"Max km/h",
	"Avg km/h",
	"Note",
];

function note(lap: LapSummary, best: number, type: SessionType): string {
	if (!lap.complete) return "Incomplete";
	if (lap.lap_time === null) return "No official time";
	if (lap.lap_time === best) return "Best";
	if (lap.fuel_used < 0) return "Refuelled";
	if (type === "RACE" && lap.lap_id === 1) return "Opening lap";
	return "";
}

/** Every lap of the session; drops down over the page, so the charts keep their size. */
export function LapTable({
	laps,
	failed,
	type,
	currentLapId,
	onLapChange,
}: LapTableProps) {
	const best = Math.min(
		...(laps ?? []).map((l) => l.lap_time ?? Number.POSITIVE_INFINITY),
	);

	return (
		<div
			id="lap-table"
			className="absolute inset-x-0 top-0 z-20 max-h-96 overflow-auto border-border border-b bg-card px-4 shadow-lg"
		>
			{failed && !laps ? (
				<p className="p-4 text-muted-foreground text-sm">
					Could not load the laps.
				</p>
			) : (
				<table className="w-full text-left text-xs">
					<thead className="sticky top-0 bg-card text-muted-foreground">
						<tr>
							{HEADINGS.map((heading) => (
								<th key={heading} className={cn(CELL, "font-medium")}>
									{heading}
								</th>
							))}
						</tr>
					</thead>
					<tbody className="font-mono text-foreground">
						{!laps && (
							<tr>
								<td className={CELL} colSpan={HEADINGS.length}>
									<Bar className="w-full" />
								</td>
							</tr>
						)}
						{laps?.map((lap) => {
							const isBest = lap.lap_time === best;
							return (
								// The lap button is the keyboard route; the row is a bigger mouse target.
								<tr
									key={lap.lap_id}
									onClick={() => onLapChange(lap.lap_id)}
									className={cn(
										"cursor-pointer border-border border-t hover:bg-secondary/50",
										lap.lap_id === currentLapId && "bg-secondary",
									)}
								>
									<td className={CELL}>
										<button
											type="button"
											aria-label={`Lap ${lap.lap_id}`}
											aria-current={lap.lap_id === currentLapId || undefined}
											className="font-semibold"
										>
											{lap.lap_id}
										</button>
									</td>
									<td className={cn(CELL, isBest && "text-emerald-500")}>
										{lap.lap_time ? formatLapTime(lap.lap_time) : "–"}
									</td>
									<td className={cn(CELL, "text-muted-foreground")}>
										{lap.lap_time && !isBest
											? `+${(lap.lap_time - best).toFixed(2)}`
											: ""}
									</td>
									<td className={CELL}>
										{lap.fuel_used > 0 ? lap.fuel_used.toFixed(2) : "–"}
									</td>
									<td className={CELL}>{(lap.max_speed * 3.6).toFixed(0)}</td>
									<td className={CELL}>{(lap.avg_speed * 3.6).toFixed(0)}</td>
									<td className={cn(CELL, "font-sans text-muted-foreground")}>
										{note(lap, best, type)}
									</td>
								</tr>
							);
						})}
					</tbody>
				</table>
			)}
		</div>
	);
}
