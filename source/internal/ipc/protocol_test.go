package ipc

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"testing"
)

type fragmentReader struct{ r io.Reader }

func (f fragmentReader) Read(p []byte) (int, error) {
	if len(p) > 1 {
		p = p[:1]
	}
	return f.r.Read(p)
}

type shortWriter struct{ b bytes.Buffer }

func (w *shortWriter) Write(p []byte) (int, error) {
	if len(p) > 2 {
		p = p[:2]
	}
	return w.b.Write(p)
}
func TestWeek04_FrameFragmentation(t *testing.T) {
	var w shortWriter
	want := []byte(`{"text":"fragmented"}`)
	if e := WriteFrame(&w, want); e != nil {
		t.Fatal(e)
	}
	got, e := ReadFrame(fragmentReader{&w.b})
	if e != nil || !bytes.Equal(got, want) {
		t.Fatalf("frame lost bytes: %q %v", got, e)
	}
}
func TestWeek04_FrameLimits(t *testing.T) {
	for _, n := range []uint32{0, MaxMessage + 1} {
		var h [4]byte
		binary.BigEndian.PutUint32(h[:], n)
		if _, e := ReadFrame(bytes.NewReader(h[:])); e == nil {
			t.Fatalf("length %d accepted", n)
		}
	}
	if e := WriteFrame(io.Discard, bytes.Repeat([]byte{'x'}, MaxMessage+1)); e == nil {
		t.Fatal("oversized write accepted")
	}
}
func TestWeek04_InvalidMessage(t *testing.T) {
	valid := Message{1, "r1", "node-a", "hello"}
	if e := valid.Validate(); e != nil {
		t.Fatal(e)
	}
	valid.Version = 2
	if valid.Validate() == nil {
		t.Fatal("version 2 accepted")
	}
	for _, s := range []string{`{bad}`, `{"surprise":1}`, `{}{}`, strings.Repeat("x", MaxMessage+1)} {
		var m Message
		if Decode([]byte(s), &m) == nil {
			t.Fatalf("invalid data accepted: %.50s", s)
		}
	}
}

func TestMessageTextLimits(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		wantErr bool
	}{
		{name: "empty", text: "", wantErr: true},
		{name: "one byte", text: "x"},
		{name: "512 bytes", text: strings.Repeat("x", MaxTextBytes)},
		{name: "513 bytes", text: strings.Repeat("x", MaxTextBytes+1), wantErr: true},
		{name: "512 UTF-8 bytes", text: strings.Repeat("é", MaxTextBytes/2)},
		{name: "over 512 UTF-8 bytes", text: strings.Repeat("é", MaxTextBytes/2+1), wantErr: true},
		{name: "invalid UTF-8", text: string([]byte{0xff}), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := Message{
				Version:   Version,
				RequestID: "r1",
				NodeID:    "node-a",
				Text:      tt.text,
			}
			err := m.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
