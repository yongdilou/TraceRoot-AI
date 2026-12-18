// Command worker is reserved for future asynchronous consumers.
// This foundation intentionally does not claim to run investigation or patrol jobs.
package main

import "log/slog"

func main() {
	slog.Info("TraceRoot worker scaffold: no queue consumers are enabled in this release")
}
