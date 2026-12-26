import { CHART_LANES } from "../../lib/chartConfigs";
import { cn } from "../../lib/utils";
import { CHART_FRAME_CLASS, ChartLane } from "../ChartLane";

/**
 * Inline placeholder bar. Put it inside the same text element the real value
 * would use, so the line height (and therefore the layout) stays identical.
 * Size the width in `ch` inside font-mono text to match the final string.
 */
export function Bar({ className }: { className?: string }) {
	return (
		<span
			aria-hidden
			className={cn(
				"inline-block h-[0.8em] w-16 animate-pulse rounded-sm bg-secondary align-middle",
				className,
			)}
		/>
	);
}

/** The real chart lanes with a pulsing box where each plot goes. */
export function TelemetryChartsSkeleton() {
	return (
		<div className={CHART_FRAME_CLASS} aria-busy>
			{CHART_LANES.map((lane) => (
				<ChartLane key={lane.channels[0].dataKey} lane={lane}>
					<div className="h-full p-1.5">
						<div className="h-full animate-pulse rounded bg-secondary/50" />
					</div>
				</ChartLane>
			))}
		</div>
	);
}
