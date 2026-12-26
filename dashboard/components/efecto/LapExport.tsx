import { Download } from "lucide-react";
import { useRef, useState } from "react";
import type { SessionType } from "../../lib/sessions";

interface LapExportProps {
	sessionId: string;
	lapId: number;
	type: SessionType;
}

/** Export button with a pop-out to download the current lap or copy notebook code for it. */
export function LapExport({ sessionId, lapId, type }: LapExportProps) {
	const dialogRef = useRef<HTMLDialogElement>(null);
	const codeRef = useRef<HTMLPreElement>(null);
	const [copyLabel, setCopyLabel] = useState("Copy code");

	const code = `import pandas as pd

base = "${window.location.origin}/api/sessions/${sessionId}"
lap = pd.read_csv(f"{base}/laps/${lapId}.csv?type=${type}")
lap.plot(x="lap_dist_pct", y="speed")`;

	const copy = async () => {
		try {
			await navigator.clipboard.writeText(code);
			setCopyLabel("Copied");
		} catch {
			// Browsers only allow clipboard access over HTTPS or on localhost.
			if (codeRef.current) {
				window.getSelection()?.selectAllChildren(codeRef.current);
			}
			setCopyLabel("Selected: press Ctrl/Cmd+C");
		}
	};

	return (
		<>
			<button
				type="button"
				aria-label="Export lap"
				title="Export lap"
				onClick={() => {
					setCopyLabel("Copy code");
					dialogRef.current?.showModal();
				}}
				className="rounded-md border border-border bg-card p-1.5 text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
			>
				<Download className="h-4 w-4" />
			</button>
			<dialog
				ref={dialogRef}
				aria-labelledby="export-title"
				className="m-auto w-full max-w-2xl rounded-lg border border-border bg-card p-5 text-foreground backdrop:bg-black/60"
			>
				<div className="mb-1 flex items-center justify-between">
					<h2 id="export-title" className="font-medium text-sm">
						Export lap {lapId}
					</h2>
					<button
						type="button"
						onClick={() => dialogRef.current?.close()}
						className="rounded-md px-2 py-1 text-muted-foreground text-xs hover:text-foreground"
					>
						Close
					</button>
				</div>
				<p className="mb-3 text-muted-foreground text-xs">
					The code needs Python with pandas and matplotlib. Speeds are in m/s,
					and distance, throttle and brake run from 0 to 1.
				</p>
				<pre
					ref={codeRef}
					className="mb-3 overflow-x-auto rounded-md border border-border bg-background p-3 font-mono text-xs"
				>
					{code}
				</pre>
				<div className="flex items-center gap-2 font-medium text-xs">
					<button
						type="button"
						onClick={copy}
						className="rounded-md bg-primary px-3 py-1.5 text-primary-foreground"
					>
						{copyLabel}
					</button>
					<a
						href={`/api/sessions/${sessionId}/laps/${lapId}.csv?type=${type}`}
						download={`${sessionId}-${type.toLowerCase()}-lap-${lapId}.csv`}
						className="rounded-md border border-border px-3 py-1.5 hover:bg-secondary"
					>
						Download CSV
					</a>
				</div>
			</dialog>
		</>
	);
}
