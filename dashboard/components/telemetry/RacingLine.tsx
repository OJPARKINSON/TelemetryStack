import type { FeatureCollection } from "geojson";
import type { GeoJSONSource } from "maplibre-gl";
import React, { useEffect } from "react";
import { useMap } from "../ui/map/MapContext";

function RacingLine({
	dataWithGPSCoordinates,
}: {
	dataWithGPSCoordinates: FeatureCollection;
}) {
	const { map, isLoaded } = useMap();

	useEffect(() => {
		if (!isLoaded || !map) return;

		try {
			if (!map.getSource("racing-line")) {
				map.addSource("racing-line", {
					type: "geojson",
					data: { type: "FeatureCollection", features: [] },
				});
			}

			if (!map.getLayer("racing-line-layer")) {
				map.addLayer({
					id: "racing-line-layer",
					type: "line",
					source: "racing-line",
					paint: {
						"line-color": ["get", "color"],
						"line-width": 2,
						"line-opacity": 1,
					},
					layout: {
						"line-cap": "round",
						"line-join": "round",
					},
				});
			}
		} catch {
			// style not ready yet
		}

		return () => {
			try {
				if (map.getLayer("racing-line-layer"))
					map.removeLayer("racing-line-layer");
				if (map.getSource("racing-line")) map.removeSource("racing-line");
			} catch {
				// ignore — map may already be removed
			}
		};
	}, [isLoaded, map]);

	// Swaps the data in place, so the line doesn't vanish for a moment on a new lap.
	useEffect(() => {
		if (!isLoaded || !map || !dataWithGPSCoordinates?.features) return;
		try {
			map
				.getSource<GeoJSONSource>("racing-line")
				?.setData(dataWithGPSCoordinates);
		} catch {
			// style not ready yet
		}
	}, [isLoaded, map, dataWithGPSCoordinates]);

	return null;
}

export const MemoizedRacingLine = React.memo(RacingLine);
