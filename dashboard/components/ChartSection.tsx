import React, { useState } from "react";
import { CHART_CONFIGS, GAP_CONFIG } from "../lib/chartConfigs";
import type { ComparedPoint } from "../lib/compareLaps";
import { CHART_GRID_CLASS } from "./ChartCard";
import { TelemetryChart } from "./TelemetryChart";

/** `compareLabel` is set when telemetryData carries a second lap: overlays it and adds the time gap. */
interface ChartSectionProps {
	telemetryData: ComparedPoint[];
	compareLabel?: string;
	onMouseLeave?: () => void;
	onHover?: (index: number | null) => void;
	xDomain?: [number, number];
	sectorStartPct: number[];
}

const ChartSection = React.memo(function ChartSection({
	telemetryData,
	compareLabel,
	onMouseLeave,
	onHover,
	xDomain,
	sectorStartPct,
}: ChartSectionProps) {
	// One owner for the popover so two charts can never show it at once
	const [hoveredKey, setHoveredKey] = useState<string | null>(null);

	return (
		// biome-ignore lint/a11y/noStaticElementInteractions: na
		<div
			className={`${CHART_GRID_CLASS} animate-fade-in`}
			onMouseLeave={() => {
				setHoveredKey(null);
				onMouseLeave?.();
			}}
		>
			{(compareLabel ? [...CHART_CONFIGS, GAP_CONFIG] : CHART_CONFIGS).map(
				(config) => (
					<TelemetryChart
						onHover={onHover}
						showTooltip={hoveredKey === config.dataKey}
						onHoverChart={setHoveredKey}
						key={config.dataKey}
						config={config}
						compareLabel={compareLabel}
						chartData={telemetryData}
						xDomain={xDomain}
						sectorStartPct={config === GAP_CONFIG ? sectorStartPct : undefined}
						ReferenceLineX={telemetryData?.[0]?.LapDistPct ?? 0}
					/>
				),
			)}
		</div>
	);
});

ChartSection.displayName = "ChartSection";

export default ChartSection;
