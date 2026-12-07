package mailbox

import (
	"fmt"
	"testing"
	"time"
)

var benchMsgSink []Message

func BenchmarkMaildir_Enqueue(b *testing.B) {
	dir := b.TempDir()
	md, err := New(dir)
	if err != nil {
		b.Fatalf("New() failed: %v", err)
	}

	msg := Message{
		ID:        "bench-enqueue-msg",
		Kind:      "task_update",
		Timestamp: time.Now().UTC(),
		Sender:    "agent-bench",
		Content:   "benchmark payload content for mailbox enqueue performance analysis",
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		msg.ID = fmt.Sprintf("bench-msg-%d", i)
		if err := md.Enqueue(msg); err != nil {
			b.Fatalf("Enqueue() failed: %v", err)
		}
	}
}

func BenchmarkMaildir_Drain(b *testing.B) {
	dir := b.TempDir()
	md, err := New(dir)
	if err != nil {
		b.Fatalf("New() failed: %v", err)
	}

	msg := Message{
		ID:        "bench-drain-msg",
		Kind:      "test",
		Timestamp: time.Now().UTC(),
		Sender:    "bench-sender",
		Content:   "benchmark payload content",
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		b.StopTimer()
		for j := 0; j < 10; j++ {
			msg.ID = fmt.Sprintf("batch-msg-%d-%d", i, j)
			_ = md.Enqueue(msg)
		}
		b.StartTimer()

		drained, err := md.Drain()
		if err != nil {
			b.Fatalf("Drain() failed: %v", err)
		}
		if len(drained) != 10 {
			b.Fatalf("expected 10 drained, got %d", len(drained))
		}
		benchMsgSink = drained
	}
}

func BenchmarkMaildir_Roundtrip(b *testing.B) {
	dir := b.TempDir()
	md, err := New(dir)
	if err != nil {
		b.Fatalf("New() failed: %v", err)
	}

	msg := Message{
		ID:        "roundtrip-msg",
		Kind:      "rpc_event",
		Timestamp: time.Now().UTC(),
		Sender:    "peer-node",
		Content:   "roundtrip payload data",
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		msg.ID = fmt.Sprintf("roundtrip-%d", i)
		if err := md.Enqueue(msg); err != nil {
			b.Fatalf("Enqueue() failed: %v", err)
		}

		drained, err := md.Drain()
		if err != nil {
			b.Fatalf("Drain() failed: %v", err)
		}
		if len(drained) != 1 {
			b.Fatalf("expected 1 drained, got %d", len(drained))
		}
		benchMsgSink = drained
	}
}
