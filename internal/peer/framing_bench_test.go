package peer

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"testing"
)

var (
	benchByteSink []byte
	benchReqSink  Request
	benchRespSink Response
	benchCapsSink *Capabilities
)

func BenchmarkFraming_MarshalRequest(b *testing.B) {
	req := Request{
		JSONRPC: "2.0",
		ID:      42,
		Method:  "agent/task/dispatch",
		Params:  json.RawMessage(`{"task_id":"task-999","objective":"compile test binary","timeout_sec":120}`),
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		data, err := json.Marshal(&req)
		if err != nil {
			b.Fatalf("json.Marshal failed: %v", err)
		}
		benchByteSink = data
	}
}

func BenchmarkFraming_UnmarshalRequest(b *testing.B) {
	raw := []byte(`{"jsonrpc":"2.0","id":42,"method":"agent/task/dispatch","params":{"task_id":"task-999","objective":"compile test binary","timeout_sec":120}}`)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		var req Request
		if err := json.Unmarshal(raw, &req); err != nil {
			b.Fatalf("json.Unmarshal failed: %v", err)
		}
		benchReqSink = req
	}
}

func BenchmarkFraming_MarshalResponse(b *testing.B) {
	resp := Response{
		JSONRPC: "2.0",
		ID:      42,
		Result:  json.RawMessage(`{"status":"completed","output":"all tests passed cleanly"}`),
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		data, err := json.Marshal(&resp)
		if err != nil {
			b.Fatalf("json.Marshal failed: %v", err)
		}
		benchByteSink = data
	}
}

func BenchmarkFraming_UnmarshalResponse(b *testing.B) {
	raw := []byte(`{"jsonrpc":"2.0","id":42,"result":{"status":"completed","output":"all tests passed cleanly"}}`)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		var resp Response
		if err := json.Unmarshal(raw, &resp); err != nil {
			b.Fatalf("json.Unmarshal failed: %v", err)
		}
		benchRespSink = resp
	}
}

func BenchmarkCapabilities_Roundtrip(b *testing.B) {
	caps := DefaultCapabilities()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		data, err := json.Marshal(caps)
		if err != nil {
			b.Fatalf("Marshal failed: %v", err)
		}
		var decoded Capabilities
		if err := json.Unmarshal(data, &decoded); err != nil {
			b.Fatalf("Unmarshal failed: %v", err)
		}
		benchCapsSink = &decoded
	}
}

func BenchmarkFraming_StreamWrite(b *testing.B) {
	payload := []byte(`{"jsonrpc":"2.0","id":100,"method":"agent/message/send","params":{"content":"ping"}}`)
	var buf bytes.Buffer
	writer := bufio.NewWriter(&buf)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		buf.Reset()
		writer.Reset(&buf)
		_, _ = writer.Write(payload)
		_ = writer.WriteByte('\n')
		_ = writer.Flush()
	}
}

func BenchmarkSession_PipeStreaming(b *testing.B) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	payload := []byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n")
	scanner := bufio.NewScanner(server)

	go func() {
		for {
			if _, err := client.Write(payload); err != nil {
				return
			}
		}
	}()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if !scanner.Scan() {
			b.Fatalf("scanner.Scan() failed: %v", scanner.Err())
		}
		benchByteSink = scanner.Bytes()
	}
}
