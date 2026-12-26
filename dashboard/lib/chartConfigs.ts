export type ChartConfig = {
	title: string;
	dataKey: string;
	color: string;
	unit: string;
	/** Grows when the data goes past it. */
	yDomain: [number | "auto", number | "auto"];
	ticks?: number[];
	filled?: boolean;
};

export type ChartLaneConfig = {
	/** Drawn over each other, on the first one's scale. */
	channels: ChartConfig[];
	/** Share of the chart's height. */
	weight: number;
	/** Belongs with the lane above, so no divider between them. */
	joined?: boolean;
};

// Kept outside the lazily loaded chart bundle so the loading skeleton can
// render the same lanes (titles, units, count) without pulling in recharts.
export const CHART_LANES: ChartLaneConfig[] = [
	{
		weight: 2.4,
		channels: [
			{
				title: "Throttle",
				dataKey: "Throttle",
				color: "#22c55e",
				unit: "%",
				yDomain: [0, 100],
				ticks: [0, 50, 100],
			},
			{
				title: "Brake",
				dataKey: "Brake",
				color: "#ef4444",
				unit: "%",
				yDomain: [0, 100],
				filled: true,
			},
		],
	},
	{
		weight: 2.8,
		channels: [
			{
				title: "Speed",
				dataKey: "Speed",
				color: "#f97316",
				unit: "km/h",
				yDomain: [50, 300],
				ticks: [100, 200, 300],
			},
		],
	},
	{
		weight: 1.1,
		channels: [
			{
				title: "Gear",
				dataKey: "Gear",
				color: "#8b5cf6",
				unit: "",
				yDomain: [1, 6],
				ticks: [2, 4, 6],
			},
		],
	},
	{
		weight: 1.3,
		joined: true,
		channels: [
			{
				title: "RPM",
				dataKey: "RPM",
				color: "#06b6d4",
				unit: "",
				yDomain: [4000, 8000],
				ticks: [4000, 6000, 8000],
			},
		],
	},
	{
		weight: 1.6,
		channels: [
			{
				title: "Steering",
				dataKey: "SteeringWheelAngle",
				color: "#3b82f6",
				unit: "deg",
				yDomain: [-150, 150],
				ticks: [-90, 0, 90],
			},
		],
	},
];

/** Shown under the channels when a second lap is overlaid; above zero is slower. */
export const GAP_CONFIG: ChartConfig = {
	title: "Gap",
	dataKey: "Gap",
	color: "#eab308",
	unit: "s",
	yDomain: ["auto", "auto"],
};

export const GAP_LANE: ChartLaneConfig = {
	weight: 1.2,
	channels: [GAP_CONFIG],
};

/** A channel's value for the readout; the unit is shown next to the title. */
export function formatChannel(dataKey: string, value: unknown): string {
	if (typeof value !== "number") return "—";
	const rounded = Math.round(value);
	switch (dataKey) {
		case "Gap":
			return `${value > 0 ? "+" : ""}${value.toFixed(2)} ${value > 0 ? "slower" : "faster"}`;
		case "Gear":
			return value === 0 ? "N" : value < 0 ? "R" : String(value);
		case "SteeringWheelAngle":
			// iRacing counts left as positive
			return rounded === 0
				? "0"
				: `${Math.abs(rounded)} ${rounded > 0 ? "L" : "R"}`;
		default:
			return String(rounded);
	}
}

/**
 * The gearbox passes through neutral on every shift, which would draw as a
 * spike, so a moving car keeps its last gear.
 * shortcut: coasting in neutral also shows the last gear, time the neutral if that matters.
 */
export function shownGear(
	gear: number,
	speedMs: number,
	previous: number,
): number {
	return gear === 0 && speedMs > 5 ? previous : gear;
}
