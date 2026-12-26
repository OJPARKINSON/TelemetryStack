import { memo, useCallback } from "react";
import {
	CartesianGrid,
	DefaultZIndexes,
	Line,
	LineChart,
	ReferenceLine,
	ResponsiveContainer,
	Tooltip,
	XAxis,
	YAxis,
} from "recharts";
import { formatLapTime } from "../lib/format";
import type { ComparedPoint } from "../lib/compareLaps";
import { ChartCard } from "./ChartCard";
import { type ChartConfig, GAP_CONFIG } from "../lib/chartConfigs";

interface TelemetryChartProps {
	config: ChartConfig;
	chartData: ComparedPoint[];
	compareLabel?: string;
	ReferenceLineX: number;
	/** LapDistPct range to show; the whole lap when undefined. */
	xDomain?: [number, number];
	/** Marks where each sector starts (0-1) in place of the vertical grid lines. */
	sectorStartPct?: number[];
	onHover?: (index: number | null) => void;
	showTooltip: boolean;
	onHoverChart: (dataKey: string) => void;
}

function formatTick(value: number): string {
	return Number.isInteger(value) ? String(value) : value.toFixed(0);
}

function formatGapTick(value: number): string {
	return value.toFixed(1);
}

function formatValue(value: unknown, digits: number): string {
	if (typeof value !== "number") return "—";
	return Number.isInteger(value) ? String(value) : value.toFixed(digits);
}

const CHART_MARGIN = { top: 5, right: 5, left: 5, bottom: 5 };
// The whole lap, so a lap that stops early isn't stretched to fill the chart.
const X_AXIS_DOMAIN: [number, number] = [0, 100];
const Y_AXIS_TICK = { fill: "var(--muted-foreground)", fontSize: 10 };
const Y_AXIS_LINE = { stroke: "var(--border)" };

function CustomTooltip({ active, payload, config, compareLabel }: any) {
	if (active && payload?.length) {
		const dataPoint = payload[0].payload as ComparedPoint;
		const digits = config === GAP_CONFIG ? 2 : 1;
		const other =
			dataPoint.Compare?.[config.dataKey as keyof typeof dataPoint.Compare];

		return (
			<div className="rounded border border-border bg-card p-2 shadow-lg">
				<p className="font-medium text-foreground text-xs">
					{config.title}:{" "}
					{formatValue(
						dataPoint[config.dataKey as keyof ComparedPoint],
						digits,
					)}{" "}
					{config.unit}
				</p>
				{compareLabel && other !== undefined && (
					<p className="text-foreground text-xs">
						{compareLabel}: {formatValue(other, digits)} {config.unit}
					</p>
				)}
				<p className="text-xs text-muted-foreground">
					Distance: {dataPoint.LapDistPct?.toFixed(1)} %
				</p>
				<p className="text-xs text-muted-foreground">
					Lap Time: {formatLapTime(dataPoint.LapCurrentLapTime)}
				</p>
			</div>
		);
	}
	return null;
}

export const TelemetryChart = memo(function TelemetryChart({
	config,
	chartData,
	compareLabel,
	ReferenceLineX,
	xDomain,
	sectorStartPct,
	onHover,
	showTooltip,
	onHoverChart,
}: TelemetryChartProps) {
	const handleMouseMove = useCallback(
		(e: any) => {
			if (onHover) {
				onHover(e.activeIndex as number);
			}
		},
		[onHover],
	);

	return (
		<ChartCard config={config}>
			<ResponsiveContainer width="100%" height="100%">
				<LineChart
					data={chartData}
					margin={CHART_MARGIN}
					syncId="telemetry-charts"
					onMouseMove={handleMouseMove}
					onMouseEnter={() => onHoverChart(config.dataKey)}
				>
					<CartesianGrid
						strokeDasharray="3 3"
						stroke="var(--border)"
						opacity={0.3}
						vertical={!sectorStartPct}
					/>
					<XAxis
						dataKey="LapDistPct"
						domain={xDomain ?? X_AXIS_DOMAIN}
						allowDataOverflow
						type="number"
						scale="linear"
						hide
					/>
					<YAxis
						domain={config.yDomain}
						tick={Y_AXIS_TICK}
						axisLine={Y_AXIS_LINE}
						tickLine={Y_AXIS_LINE}
						tickFormatter={config === GAP_CONFIG ? formatGapTick : formatTick}
						width={40}
					/>
					{/* Synced charts still draw the cursor line; only the hovered one shows the popover */}
					<Tooltip
						isAnimationActive={false}
						content={
							showTooltip ? (
								<CustomTooltip config={config} compareLabel={compareLabel} />
							) : (
								() => null
							)
						}
					/>

					{compareLabel && config !== GAP_CONFIG && (
						<Line
							type="linear"
							dataKey={`Compare.${config.dataKey}`}
							stroke="var(--muted-foreground)"
							strokeWidth={1.5}
							dot={false}
							activeDot={false}
							zIndex={DefaultZIndexes.line - 1} // behind the main lap
							isAnimationActive={false}
							connectNulls={false}
						/>
					)}
					{sectorStartPct?.map((start, i) => (
						<ReferenceLine
							key={start}
							x={start * 100}
							stroke="var(--border)"
							label={{
								value: `S${i + 1}`,
								position: "insideTopLeft",
								fill: "var(--muted-foreground)",
								fontSize: 9,
							}}
						/>
					))}
					{config === GAP_CONFIG && (
						<ReferenceLine y={0} stroke="var(--muted-foreground)" />
					)}
					<Line
						type="linear"
						dataKey={config.dataKey}
						stroke={config.color}
						strokeWidth={1.5}
						dot={false}
						isAnimationActive={false}
						connectNulls={false}
					/>

					<ReferenceLine
						x={ReferenceLineX || 0}
						stroke="var(--foreground)"
						strokeWidth={1}
						strokeDasharray="2 2"
					/>
				</LineChart>
			</ResponsiveContainer>
		</ChartCard>
	);
});

TelemetryChart.displayName = "TelemetryChart";
