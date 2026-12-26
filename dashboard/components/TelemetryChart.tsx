import { memo, useCallback } from "react";
import {
	Area,
	CartesianGrid,
	ComposedChart,
	Line,
	ReferenceLine,
	ResponsiveContainer,
	Tooltip,
	XAxis,
	YAxis,
} from "recharts";
import { type ChartConfig, GAP_CONFIG } from "../lib/chartConfigs";
import type { ComparedPoint } from "../lib/compareLaps";

interface TelemetryChartProps {
	/** Drawn over each other, on the first one's scale. */
	channels: ChartConfig[];
	chartData: ComparedPoint[];
	/** Overlays the other lap, dashed. */
	comparing: boolean;
	/** LapDistPct range to show; the whole lap when undefined. */
	xDomain?: [number, number];
	/** Where each sector starts (0-1). */
	sectorStartPct: number[];
	showSectorNames: boolean;
	onHover?: (index: number | null) => void;
}

function formatTick(value: number): string {
	return Math.abs(value) >= 1000 ? `${value / 1000}k` : value.toFixed(0);
}

function formatGapTick(value: number): string {
	return value.toFixed(1);
}

const CHART_MARGIN = { top: 7, right: 0, left: 0, bottom: 7 };
// The whole lap, so a lap that stops early isn't stretched to fill the chart.
const X_AXIS_DOMAIN: [number, number] = [0, 100];
const AXIS_TICK = { fill: "var(--muted-foreground)", fontSize: 10 };
const CURSOR = { stroke: "var(--foreground)", strokeWidth: 1 };
const ACTIVE_DOT = { r: 3 };
// The values are in the lane's readout; the tooltip only draws the synced cursor line.
const noContent = () => null;

export const TelemetryChart = memo(function TelemetryChart({
	channels,
	chartData,
	comparing,
	xDomain = X_AXIS_DOMAIN,
	sectorStartPct,
	showSectorNames,
	onHover,
}: TelemetryChartProps) {
	const handleMouseMove = useCallback(
		(e: any) => {
			if (onHover) {
				onHover(e.activeIndex as number);
			}
		},
		[onHover],
	);

	const [scale] = channels;
	const isGap = scale === GAP_CONFIG;
	const sectorTicks = sectorStartPct
		.map((start) => start * 100)
		.filter((start) => start >= xDomain[0] && start < xDomain[1]);

	return (
		<ResponsiveContainer width="100%" height="100%">
			<ComposedChart
				data={chartData}
				margin={CHART_MARGIN}
				syncId="telemetry-charts"
				onMouseMove={handleMouseMove}
			>
				<CartesianGrid
					strokeDasharray="3 3"
					stroke="var(--border)"
					opacity={0.5}
					vertical={false}
				/>
				<XAxis
					dataKey="LapDistPct"
					domain={xDomain}
					allowDataOverflow
					type="number"
					scale="linear"
					hide={!showSectorNames}
					height={16}
					ticks={sectorTicks}
					interval={0}
					tickFormatter={(start: number) =>
						`S${sectorStartPct.findIndex((s) => s * 100 === start) + 1}`
					}
					tick={AXIS_TICK}
					axisLine={false}
					tickLine={false}
				/>
				<YAxis
					domain={scale.yDomain}
					ticks={scale.ticks}
					tickCount={4}
					interval={0}
					tick={AXIS_TICK}
					axisLine={false}
					tickLine={false}
					tickFormatter={isGap ? formatGapTick : formatTick}
					width={36}
				/>
				<Tooltip
					isAnimationActive={false}
					cursor={CURSOR}
					content={noContent}
				/>
				{sectorTicks.map((start) => (
					<ReferenceLine key={start} x={start} stroke="var(--border)" />
				))}
				{isGap && <ReferenceLine y={0} stroke="var(--muted-foreground)" />}

				{/* The other lap first, so it sits behind the main one */}
				{comparing &&
					!isGap &&
					channels.map(({ dataKey, color }) => (
						<Line
							key={`Compare.${dataKey}`}
							type={dataKey === "Gear" ? "stepAfter" : "linear"}
							dataKey={`Compare.${dataKey}`}
							stroke={color}
							strokeWidth={1.2}
							strokeDasharray="4 2"
							strokeOpacity={0.6}
							dot={false}
							activeDot={false}
							isAnimationActive={false}
							connectNulls={false}
						/>
					))}
				{channels.map(({ dataKey, color, filled }) =>
					filled ? (
						<Area
							key={dataKey}
							type="linear"
							dataKey={dataKey}
							stroke={color}
							strokeWidth={1.5}
							fill={color}
							fillOpacity={0.18}
							dot={false}
							activeDot={ACTIVE_DOT}
							isAnimationActive={false}
							connectNulls={false}
						/>
					) : (
						<Line
							key={dataKey}
							type={dataKey === "Gear" ? "stepAfter" : "linear"}
							dataKey={dataKey}
							stroke={color}
							strokeWidth={1.5}
							dot={false}
							activeDot={ACTIVE_DOT}
							isAnimationActive={false}
							connectNulls={false}
						/>
					),
				)}
			</ComposedChart>
		</ResponsiveContainer>
	);
});

TelemetryChart.displayName = "TelemetryChart";
