import { useEffect } from "react";
import { useSWRConfig } from "swr";
import { fetcherBR, telemetryFetcher } from "../lib/Fetch";
import { lapUrl, type SessionType } from "../lib/sessions";

/** Fetches a lap into the SWR cache before it is opened; does nothing while `lap` is undefined. */
export function usePreloadLap(
	sessionId: string,
	lap: number | undefined,
	type: SessionType,
) {
	const { cache, mutate } = useSWRConfig();

	useEffect(() => {
		if (lap === undefined) return;
		const preload = (
			url: string,
			fetchData: (url: string) => Promise<unknown>,
		) => {
			if (cache.get(url)?.data) return;
			fetchData(url)
				.then((data) => mutate(url, data, { revalidate: false }))
				.catch(() => {}); // opening the lap fetches it again and shows any error
		};
		preload(lapUrl(sessionId, lap, type), telemetryFetcher);
		preload(lapUrl(sessionId, lap, type, "/geojson"), fetcherBR);
	}, [sessionId, lap, type, cache, mutate]);
}
