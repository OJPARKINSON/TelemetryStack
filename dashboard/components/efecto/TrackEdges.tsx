import type { FeatureCollection } from "geojson";
import useSWR from "swr";

import { fetcher } from "../../lib/Fetch";
import { MapRoute } from "../ui/map/MapRoute";

// Track edges from track-atlas: Daytona from FDEP 2021 imagery, Le Mans from IGN BD ORTHO 2022.
// © OpenStreetMap contributors, ODbL. Red dashes are spans where the atlas couldn't see the edge.
// shortcut: no iRacing→imagery offset correction, one layout per track matched by name; fine for eyeballing, fix before shipping.
const EDGE_FILES: [match: string, file: string][] = [
	["daytona", "daytona-gp.geojson"], // road course only
	["24-heures", "lemans-24h.geojson"], // full 24h layout
];

// Constant because MapRoute rebuilds its layer, without coordinates, when the array changes.
const DASH: [number, number] = [2, 2];

function edgesFile(trackName: string | undefined) {
	const name = trackName?.toLowerCase() ?? "";
	return EDGE_FILES.find(([match]) => name.includes(match))?.[1];
}

/** Draws nothing for tracks without an edge file. */
export function TrackEdges({ trackName }: { trackName: string | undefined }) {
	const file = edgesFile(trackName);
	const { data } = useSWR<FeatureCollection, Error>(
		file ? `${import.meta.env.BASE_URL}beta/${file}` : null,
		fetcher,
	);
	if (!data) return null;

	const lines = data.features.flatMap((f) => {
		const role = f.properties?.role as string;
		const g = f.geometry;
		if (g.type === "LineString")
			return [{ role, coords: g.coordinates as [number, number][] }];
		if (g.type === "MultiLineString")
			return g.coordinates.map((c) => ({
				role,
				coords: c as [number, number][],
			}));
		return [];
	});

	return lines.map(({ role, coords }, i) => (
		<MapRoute
			// biome-ignore lint/suspicious/noArrayIndexKey: static file, order never changes
			key={i}
			id={`atlas-${role}-${i}`}
			coordinates={coords}
			color={role === "edge_unseen" ? "#ef4444" : "#ffffff"}
			width={role === "midline" ? 1 : 1.5}
			opacity={role === "midline" ? 0.3 : 0.8}
			dashArray={
				role === "edge_left" || role === "edge_right" ? undefined : DASH
			}
			interactive={false}
		/>
	));
}
