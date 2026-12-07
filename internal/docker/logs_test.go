package docker

import (
	"bytes"
	"context"
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

func TestStreamTTYLogs(t *testing.T) {
	input := "line one\nline two\nline three\n"
	reader := strings.NewReader(input)
	ch := make(chan LogLine, 10)

	err := streamTTYLogs(context.Background(), reader, ch)
	if err != nil {
		t.Fatalf("streamTTYLogs error: %v", err)
	}
	close(ch)

	var lines []string
	for l := range ch {
		lines = append(lines, l.Line)
	}

	want := []string{"line one", "line two", "line three"}
	if len(lines) != len(want) {
		t.Fatalf("streamTTYLogs: got %d lines, want %d", len(lines), len(want))
	}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("streamTTYLogs: line[%d] = %q, want %q", i, lines[i], w)
		}
	}
}

func TestStreamTTYLogs_EmptyInput(t *testing.T) {
	reader := strings.NewReader("")
	ch := make(chan LogLine, 10)

	err := streamTTYLogs(context.Background(), reader, ch)
	if err != nil {
		t.Fatalf("streamTTYLogs empty input error: %v", err)
	}
	close(ch)

	count := 0
	for range ch {
		count++
	}
	if count != 0 {
		t.Errorf("streamTTYLogs empty: got %d lines, want 0", count)
	}
}

func TestStreamTTYLogs_ContextCancelled(t *testing.T) {
	// Use a reader that blocks forever (pipe style), but cancel immediately
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// With a cancelled context and blocking reader, streamTTYLogs should return quickly
	reader := strings.NewReader("line\n")
	ch := make(chan LogLine) // unbuffered, so send will block

	done := make(chan error, 1)
	go func() {
		done <- streamTTYLogs(ctx, reader, ch)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("streamTTYLogs with cancelled context: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("streamTTYLogs with cancelled context did not return in time")
	}
}

func TestStreamTTYLogs_StreamField(t *testing.T) {
	reader := strings.NewReader("hello\n")
	ch := make(chan LogLine, 1)

	err := streamTTYLogs(context.Background(), reader, ch)
	if err != nil {
		t.Fatalf("streamTTYLogs error: %v", err)
	}

	select {
	case line := <-ch:
		if line.Stream != "stdout" {
			t.Errorf("streamTTYLogs stream = %q, want %q", line.Stream, "stdout")
		}
	default:
		t.Fatal("streamTTYLogs: no line received")
	}
}

// buildMuxFrame creates a Docker multiplexed log frame.
// streamType: 1 = stdout, 2 = stderr
func buildMuxFrame(streamType byte, payload string) []byte {
	header := make([]byte, 8, 8+len(payload))
	header[0] = streamType
	binary.BigEndian.PutUint32(header[4:8], uint32(len(payload)))
	return append(header, []byte(payload)...)
}

func TestStreamMuxLogs_StdoutAndStderr(t *testing.T) {
	var buf bytes.Buffer
	buf.Write(buildMuxFrame(1, "stdout line\n"))
	buf.Write(buildMuxFrame(2, "stderr line\n"))

	ch := make(chan LogLine, 10)
	err := streamMuxLogs(context.Background(), &buf, ch)
	if err != nil {
		t.Fatalf("streamMuxLogs error: %v", err)
	}
	close(ch)

	var lines []LogLine
	for l := range ch {
		lines = append(lines, l)
	}

	if len(lines) != 2 {
		t.Fatalf("streamMuxLogs: got %d lines, want 2", len(lines))
	}
	if lines[0].Line != "stdout line" || lines[0].Stream != "stdout" {
		t.Errorf("streamMuxLogs line[0] = {%q, %q}, want {%q, %q}", lines[0].Line, lines[0].Stream, "stdout line", "stdout")
	}
	if lines[1].Line != "stderr line" || lines[1].Stream != "stderr" {
		t.Errorf("streamMuxLogs line[1] = {%q, %q}, want {%q, %q}", lines[1].Line, lines[1].Stream, "stderr line", "stderr")
	}
}

func TestStreamMuxLogs_MultilinePayload(t *testing.T) {
	var buf bytes.Buffer
	buf.Write(buildMuxFrame(1, "line one\nline two\nline three\n"))

	ch := make(chan LogLine, 10)
	err := streamMuxLogs(context.Background(), &buf, ch)
	if err != nil {
		t.Fatalf("streamMuxLogs error: %v", err)
	}
	close(ch)

	var lines []string
	for l := range ch {
		lines = append(lines, l.Line)
	}

	want := []string{"line one", "line two", "line three"}
	if len(lines) != len(want) {
		t.Fatalf("streamMuxLogs multiline: got %d lines, want %d", len(lines), len(want))
	}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("streamMuxLogs multiline[%d] = %q, want %q", i, lines[i], w)
		}
	}
}

func TestStreamMuxLogs_ZeroSizeFrame(t *testing.T) {
	var buf bytes.Buffer
	// Write a frame with zero payload size (should be skipped)
	header := make([]byte, 8)
	header[0] = 1
	binary.BigEndian.PutUint32(header[4:8], 0)
	buf.Write(header)
	// Follow with a normal frame
	buf.Write(buildMuxFrame(1, "after zero\n"))

	ch := make(chan LogLine, 10)
	err := streamMuxLogs(context.Background(), &buf, ch)
	if err != nil {
		t.Fatalf("streamMuxLogs zero size error: %v", err)
	}
	close(ch)

	var lines []string
	for l := range ch {
		lines = append(lines, l.Line)
	}

	if len(lines) != 1 {
		t.Fatalf("streamMuxLogs zero size: got %d lines, want 1", len(lines))
	}
	if lines[0] != "after zero" {
		t.Errorf("streamMuxLogs zero size: line = %q, want %q", lines[0], "after zero")
	}
}

func TestStreamMuxLogs_EmptyInput(t *testing.T) {
	var buf bytes.Buffer
	ch := make(chan LogLine, 10)

	err := streamMuxLogs(context.Background(), &buf, ch)
	if err != nil {
		t.Fatalf("streamMuxLogs empty error: %v", err)
	}
	close(ch)

	count := 0
	for range ch {
		count++
	}
	if count != 0 {
		t.Errorf("streamMuxLogs empty: got %d lines, want 0", count)
	}
}

func TestStreamMuxLogs_ContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var buf bytes.Buffer
	buf.Write(buildMuxFrame(1, "should not arrive\n"))

	ch := make(chan LogLine) // unbuffered

	done := make(chan error, 1)
	go func() {
		done <- streamMuxLogs(ctx, &buf, ch)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("streamMuxLogs cancelled context: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("streamMuxLogs cancelled context did not return in time")
	}
}

func TestStreamMuxLogs_OversizedFrameRejected(t *testing.T) {
	var buf bytes.Buffer
	// Write a header claiming a payload larger than maxLogFrameSize
	header := make([]byte, 8)
	header[0] = 1
	binary.BigEndian.PutUint32(header[4:8], maxLogFrameSize+1)
	buf.Write(header)

	ch := make(chan LogLine, 10)
	err := streamMuxLogs(context.Background(), &buf, ch)
	if err == nil {
		t.Fatal("streamMuxLogs should return error for oversized frame")
	}
	if !strings.Contains(err.Error(), "log frame too large") {
		t.Errorf("streamMuxLogs error = %q, want 'log frame too large'", err.Error())
	}
}
