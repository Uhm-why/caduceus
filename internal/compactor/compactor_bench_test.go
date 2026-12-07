package compactor

import (
	"fmt"
	"strings"
	"testing"
)

// benchSink preserves benchmark results to prevent compiler dead-code elimination.
var benchSink string

func BenchmarkStripANSI(b *testing.B) {
	// Construct test payloads once outside of the measurement timer.
	clean := strings.Repeat("2026-12-07 12:00:00 [INFO] Worker process completed successfully with status 0\n", 20)
	sparse := strings.Repeat("2026-12-07 12:00:00 [INFO] \x1b[32mPASS\x1b[0m test execution completed\n", 20)
	dense := strings.Repeat("\x1b[2K\r\x1b[1;38;5;196m[FATAL]\x1b[0m \x1b[33mfailed at 0xdeadbeef\x1b[0m\n", 20)

	b.Run("Clean", func(b *testing.B) {
		var s string
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			s = StripANSI(clean)
		}
		benchSink = s
	})

	b.Run("Sparse", func(b *testing.B) {
		var s string
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			s = StripANSI(sparse)
		}
		benchSink = s
	})

	b.Run("Dense", func(b *testing.B) {
		var s string
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			s = StripANSI(dense)
		}
		benchSink = s
	})
}

func BenchmarkCollapseRepeatedLines(b *testing.B) {
	// 100 unique lines with no consecutive matches.
	var uniqueBuilder strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&uniqueBuilder, "event-%d: process operation acknowledged\n", i)
	}
	uniquePayload := uniqueBuilder.String()

	// 100 lines partitioned into 4 distinct repeated blocks.
	var repBuilder strings.Builder
	for i := 0; i < 25; i++ {
		repBuilder.WriteString("downloading payload chunk...\n")
	}
	for i := 0; i < 25; i++ {
		repBuilder.WriteString("waiting on cluster quorum...\n")
	}
	for i := 0; i < 25; i++ {
		repBuilder.WriteString("retrying connection attempt...\n")
	}
	for i := 0; i < 25; i++ {
		repBuilder.WriteString("flushing buffer to disk...\n")
	}
	repetitivePayload := repBuilder.String()

	b.Run("Unique", func(b *testing.B) {
		var s string
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			s = CollapseRepeatedLines(uniquePayload)
		}
		benchSink = s
	})

	b.Run("Repetitive", func(b *testing.B) {
		var s string
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			s = CollapseRepeatedLines(repetitivePayload)
		}
		benchSink = s
	})
}

func BenchmarkCompact_FullPipeline(b *testing.B) {
	tmpDir := b.TempDir()
	cfg := Config{
		MaxLines:     50,
		HeadLines:    10,
		TailLines:    10,
		SpilloverDir: tmpDir,
		EnableSpill:  true,
	}
	c := New(cfg)

	// Build a 250-line realistic noisy output: ANSI escapes, repeats, and debug traces.
	var sb strings.Builder
	for i := 0; i < 30; i++ {
		sb.WriteString("\x1b[32m[PASS]\x1b[0m initializing worker subsystem...\n")
	}
	for i := 0; i < 180; i++ {
		fmt.Fprintf(&sb, "\x1b[33m[DEBUG]\x1b[0m step %d: processing item\n", i)
	}
	for i := 0; i < 40; i++ {
		sb.WriteString("\x1b[31m[ERROR]\x1b[0m timeout contacting peer node\n")
	}
	payload := sb.String()

	var s string
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := c.Compact(payload, "bench-pipeline")
		if err != nil {
			b.Fatalf("Compact failed: %v", err)
		}
		s = out
	}
	benchSink = s
}
