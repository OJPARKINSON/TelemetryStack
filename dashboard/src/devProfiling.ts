// React's dev build compares the old and new props of every component for the browser's profiler, which
// freezes the page for 10 s when a chart gets a new lap. It skips that when console.timeStamp is missing.
// Remove this to see React's own tracks in the Performance panel.
if (import.meta.env.DEV) Reflect.deleteProperty(console, "timeStamp");
