package compactor

// Config defines thresholds and behavior for context compaction.
type Config struct {
	MaxLines     int    // MaxLines is the maximum number of lines allowed before windowing and spillover occur.
	HeadLines    int    // HeadLines is the number of leading lines preserved during windowing.
	TailLines    int    // TailLines is the number of trailing lines preserved during windowing.
	SpilloverDir string // SpilloverDir is the directory where oversized payloads are written to disk.
	EnableSpill  bool   // EnableSpill specifies whether full output is persisted to disk when windowing.
}

// DefaultConfig returns the standard compaction settings:
// 100 max lines, 25 head lines, 50 tail lines, and spillover enabled.
func DefaultConfig() Config {
	return Config{
		MaxLines:    100,
		HeadLines:   25,
		TailLines:   50,
		EnableSpill: true,
	}
}
