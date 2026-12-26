import { useMemo } from "react";
import { formatLapTime } from "../../lib/format";
import type { TelemetryDataPoint } from "../../lib/types";
import { StatBox } from "./StatBox";

interface SessionStatsProps {
	data: TelemetryDataPoint[];
	lapTime: number | undefined;
	maxSpeed: number | undefined;
	loading: boolean;
	/** The lap time comes from its own request, so it can load longer than the rest. */
	lapTimeLoading: boolean;
}

export function SessionStats({
	data,
	lapTime,
	maxSpeed,
	loading,
	lapTimeLoading,
}: SessionStatsProps) {
	const { avgSpeed, lastPoint, fuelLapsEstimate } = useMemo(() => {
		if (data.length === 0)
			return { avgSpeed: 0, lastPoint: null, fuelLapsEstimate: 0 };

		const avg = data.reduce((sum, p) => sum + (p.Speed || 0), 0) / data.length;
		const last = data[data.length - 1];
		const first = data[0];
		const fuelUsed = first.FuelLevel - last.FuelLevel;
		const fuelEst = fuelUsed > 0 ? Math.floor(last.FuelLevel / fuelUsed) : 0;

		return { avgSpeed: avg, lastPoint: last, fuelLapsEstimate: fuelEst };
	}, [data]);

	return (
		<div className="flex items-stretch border-b border-border w-full bg-background">
			<StatBox
				title="Lap Time"
				loading={lapTimeLoading}
				stat={formatLapTime(lapTime)}
				delta={lapTime ? `Δ${(lapTime % 1).toFixed(3).slice(1)}` : undefined}
			/>
			<StatBox
				title="Max Speed"
				loading={loading}
				stat={`${(maxSpeed ?? 0).toFixed(1)}`}
				unit="km/h"
			/>
			<StatBox
				title="Position"
				loading={loading}
				stat={`P${lastPoint?.PlayerCarPosition || "-"}`}
				delta={
					lastPoint?.PlayerCarPosition && lastPoint.PlayerCarPosition > 1
						? `+${lastPoint.PlayerCarPosition - 1}`
						: undefined
				}
			/>
			<StatBox
				title="Avg Speed"
				loading={loading}
				stat={`${avgSpeed.toFixed(1)}`}
				unit="km/h"
			/>
			<StatBox
				title="Fuel Remaining"
				loading={loading}
				stat={`${(lastPoint?.FuelLevel ?? 0).toFixed(1)}`}
				unit="L"
				delta={fuelLapsEstimate > 0 ? `~${fuelLapsEstimate} laps` : undefined}
			/>
		</div>
	);
}
