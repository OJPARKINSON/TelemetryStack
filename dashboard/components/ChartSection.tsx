import React from "react";
import { CHART_LANES, GAP_LANE } from "../lib/chartConfigs";
import type { ComparedPoint } from "../lib/compareLaps";
import { CHART_FRAME_CLASS, ChartLane } from "./ChartLane";
import { TelemetryChart } from "./TelemetryChart";

const LANES_WITH_GAP = [...CHART_LANES, GAP_LANE];

/** `comparing` is set when telemetryData carries a second lap: overlays it and adds the time gap. */
interface ChartSectionProps {
	telemetryData: ComparedPoint[];
	comparing: boolean;
	hoveredIndex: number | null;
	onMouseLeave?: () => void;
	onHover?: (index: number | null) => void;
	xDomain?: [number, number];
	sectorStartPct: number[];
}

const ChartSection = React.memo(function ChartSection({
	telemetryData,
	comparing,
	hoveredIndex,
	onMouseLeave,
	onHover,
	xDomain,
	sectorStartPct,
}: ChartSectionProps) {
	const lanes = comparing ? LANES_WITH_GAP : CHART_LANES;
	const point = hoveredIndex === null ? undefined : telemetryData[hoveredIndex];

	return (
		// biome-ignore lint/a11y/noStaticElementInteractions: na
		<div
			className={`${CHART_FRAME_CLASS} animate-fade-in`}
			onMouseLeave={onMouseLeave}
		>
			{lanes.map((lane, i) => (
				<ChartLane key={lane.channels[0].dataKey} lane={lane} point={point}>
					<TelemetryChart
						channels={lane.channels}
						chartData={telemetryData}
						comparing={comparing}
						xDomain={xDomain}
						sectorStartPct={sectorStartPct}
						showSectorNames={i === lanes.length - 1}
						onHover={onHover}
					/>
				</ChartLane>
			))}
		</div>
	);
});

ChartSection.displayName = "ChartSection";

export default ChartSection;
