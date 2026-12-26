import type { ReactNode } from "react";
import { type ChartLaneConfig, formatChannel } from "../lib/chartConfigs";
import type { ComparedPoint } from "../lib/compareLaps";
import { cn } from "../lib/utils";

// No recharts import here: the loading skeleton uses this frame too, and it
// must stay outside the lazily loaded chart bundle.

export const CHART_FRAME_CLASS =
	"flex h-full min-h-[640px] flex-col overflow-hidden rounded-lg border border-border";

interface ChartLaneProps {
	lane: ChartLaneConfig;
	/** The tick under the cursor, on any lane. */
	point?: ComparedPoint;
	children: ReactNode;
}

/** One lane of the combined chart: the plot, and its channels' values on the right. */
export function ChartLane({ lane, point, children }: ChartLaneProps) {
	return (
		<div
			className={cn(
				"flex min-h-0 border-border",
				!lane.joined && "border-t first:border-t-0",
			)}
			style={{ flex: `${lane.weight} 1 0` }}
		>
			<div className="relative min-w-0 flex-1">
				{/* Absolute, so the plot always gets a real height to measure */}
				<div className="absolute inset-0">{children}</div>
			</div>
			<div className="flex w-28 shrink-0 flex-col justify-center gap-1 border-border border-l px-2">
				{lane.channels.map(({ dataKey, title, unit, color }) => {
					const other = point?.Compare?.[dataKey as keyof typeof point.Compare];
					return (
						<div key={dataKey} className="flex items-stretch gap-1.5">
							<span
								className="w-1 shrink-0 rounded-full"
								style={{ backgroundColor: color }}
							/>
							<div className="min-w-0 text-[11px] leading-tight">
								<p className="truncate text-muted-foreground">
									{title} {unit}
								</p>
								<p className="h-[1.25em] whitespace-nowrap tabular-nums">
									{point && (
										<span className="font-semibold text-foreground">
											{formatChannel(
												dataKey,
												point[dataKey as keyof ComparedPoint],
											)}
										</span>
									)}
									{other !== undefined && (
										<span className="ml-1.5 text-muted-foreground">
											{formatChannel(dataKey, other)}
										</span>
									)}
								</p>
							</div>
						</div>
					);
				})}
			</div>
		</div>
	);
}
