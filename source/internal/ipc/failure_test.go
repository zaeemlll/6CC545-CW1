package ipc

import (
	"context"
	"encoding/binary"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestWeek04_ServerRejectsOversizeTCP(t *testing.T) {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer ln.Close()
	var calls atomic.Int32
	done := make(chan error, 1)
	go func() { done <- ServeTCP(ctx, ln, "node-b", 100*time.Millisecond, func(Message) { calls.Add(1) }) }()
	c, e := net.DialTimeout("tcp", ln.Addr().String(), 200*time.Millisecond)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(300 * time.Millisecond))
	var h [4]byte
	binary.BigEndian.PutUint32(h[:], MaxMessage+1)
	_, _ = c.Write(h[:])
	var b [1]byte
	n, e := c.Read(b[:])
	if e == nil || n != 0 {
		t.Error("oversize TCP frame was not rejected")
	}
	if calls.Load() != 0 {
		t.Error("rejected frame mutated inbox")
	}
	cancel()
	select {
	case e := <-done:
		if e != nil {
			t.Errorf("serve failed: %v", e)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown hung")
	}
}
func TestWeek04_UDPDropAndDeadline(t *testing.T) {
	c, e := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer c.Close()
	done := make(chan error, 1)
	var calls atomic.Int32
	go func() { done <- ServeUDP(ctx, c, "node-b", 100*time.Millisecond, func(Message) { calls.Add(1) }) }()
	remote, e := net.DialTimeout("udp", c.LocalAddr().String(), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer remote.Close()
	_ = remote.SetDeadline(time.Now().Add(150 * time.Millisecond))
	_, _ = remote.Write([]byte(`{malformed}`))
	var b [128]byte
	n, e := remote.Read(b[:])
	if e == nil || n != 0 {
		t.Error("malformed UDP request should be dropped")
	}
	if calls.Load() != 0 {
		t.Error("rejected datagram changed inbox")
	}
	cancel()
	select {
	case e := <-done:
		if e != nil {
			t.Errorf("serve: %v", e)
		}
	case <-time.After(time.Second):
		t.Fatal("UDP shutdown hung")
	}
}

func TestWeek10_ServerClosesStalledTCPFrame(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var calls atomic.Int32
	done := make(chan error, 1)

	go func() {
		done <- ServeTCP(ctx, ln, "node-b", 150*time.Millisecond, func(Message) {
			calls.Add(1)
		})
	}()

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	defer conn.Close()

	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	var header [4]byte
	binary.BigEndian.PutUint32(header[:], 20)

	if _, err := conn.Write(header[:]); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write([]byte("{}")); err != nil {
		t.Fatal(err)
	}

	var response [1]byte
	n, err := conn.Read(response[:])
	if err == nil || n != 0 {
		t.Fatalf("stalled connection was not closed: n=%d err=%v", n, err)
	}

	if calls.Load() != 0 {
		t.Fatal("incomplete frame was delivered to the message handler")
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("server shutdown failed: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("server shutdown hung")
	}
}

func TestServeTCPAcceptsMessageAfter64IdleConnections(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	received := make(chan Message, 1)
	done := make(chan error, 1)
	go func() {
		done <- ServeTCP(ctx, ln, "node-b", 2*time.Second, func(m Message) {
			received <- m
		})
	}()

	idle := make([]net.Conn, 64)
	for i := range idle {
		idle[i], err = net.DialTimeout("tcp", ln.Addr().String(), time.Second)
		if err != nil {
			for _, c := range idle[:i] {
				if c != nil {
					_ = c.Close()
				}
			}
			t.Fatalf("open idle connection %d: %v", i+1, err)
		}
	}
	defer func() {
		for _, c := range idle {
			_ = c.Close()
		}
	}()

	// Allow the server to accept the idle connections before sending
	// the valid request on a further connection.
	time.Sleep(100 * time.Millisecond)

	message := Message{
		Version:   Version,
		RequestID: "after64",
		NodeID:    "node-a",
		Text:      "valid message",
	}
	op, stop := context.WithTimeout(ctx, time.Second)
	defer stop()

	ack, err := SendTCP(op, ln.Addr().String(), message, time.Second)
	if err != nil {
		t.Fatalf("valid message after 64 idle connections failed: %v", err)
	}
	if ack.Receiver != "node-b" || ack.RequestID != message.RequestID || !ack.Accepted {
		t.Fatalf("unexpected acknowledgement: %+v", ack)
	}

	select {
	case got := <-received:
		if got != message {
			t.Fatalf("received %+v, want %+v", got, message)
		}
	case <-time.After(time.Second):
		t.Fatal("server did not deliver message after 64 idle connections")
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("server shutdown: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down")
	}
}
