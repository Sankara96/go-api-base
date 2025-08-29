package telemetry

import (
	"log"
	"os"
	"runtime"
)

func Init() {
	// Minimal, fast logging; hook to slog/zap if needed.
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
	// Ensure we use all cores
	if os.Getenv("GOMAXPROCS") == "" {
		runtime.GOMAXPROCS(runtime.NumCPU())
	}
}
