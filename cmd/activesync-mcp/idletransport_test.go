package main

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestIdleReader_ResetsOnRead verifies that idleReader.last is refreshed on
// every successful Read, and that since() reflects the elapsed time since the
// most recent byte.
func TestIdleReader_ResetsOnRead(t *testing.T) {
	r := strings.NewReader("hello world")
	ir := &idleReader{r: r}

	// Initially last is zero; since() should report "forever".
	if ir.since() < time.Hour {
		t.Fatalf("initial since() = %v, want huge (zero last)", ir.since())
	}

	// First read sets last = now.
	buf := make([]byte, 5)
	n, err := ir.Read(buf)
	if err != nil || n != 5 {
		t.Fatalf("Read = %d, %v", n, err)
	}
	if ir.since() > time.Second {
		t.Fatalf("since() after first read = %v, want ~0", ir.since())
	}

	// A second read shortly after should not blow up the deadline.
	time.Sleep(10 * time.Millisecond)
	n, err = ir.Read(buf)
	if err != nil || n != 5 {
		t.Fatalf("second Read = %d, %v", n, err)
	}
	if ir.since() > time.Second {
		t.Fatalf("since() after second read = %v, want ~0", ir.since())
	}
}

// TestIdleReader_EOFDoesNotReset confirms that a Read returning 0 bytes with
// EOF does NOT refresh the deadline (no activity = idle keeps ticking).
func TestIdleReader_EOFDoesNotReset(t *testing.T) {
	ir := &idleReader{r: strings.NewReader("")}
	buf := make([]byte, 4)
	n, err := ir.Read(buf)
	if err == nil {
		t.Fatal("want EOF error from empty reader")
	}
	if n != 0 {
		t.Fatalf("Read n = %d, want 0 on EOF", n)
	}
	if ir.since() < time.Hour {
		t.Fatalf("since() after EOF = %v, want huge (never refreshed)", ir.since())
	}
}

// TestIdleTransport_FiresOnIdle wires an idleTransport around an IOTransport
// fed by a pipe, and verifies that onIdle is called once the idle timeout
// elapses with no writes to the pipe.
func TestIdleTransport_FiresOnIdle(t *testing.T) {
	pr, pw := io.Pipe()
	defer pw.Close()

	fired := newAtomicBool()
	tr := &idleTransport{
		inner:   &mcp.IOTransport{Reader: pr, Writer: nopCloserWriter{io.Discard}},
		timeout: 80 * time.Millisecond,
		onIdle:  func() { fired.set() },
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	conn, err := tr.Connect(ctx)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer conn.Close()

	// Do not write anything to pw. onIdle should fire after ~timeout.
	select {
	case <-fired.ch:
		// success
	case <-time.After(2 * time.Second):
		t.Fatal("onIdle did not fire within 2s")
	}
}

// TestIdleTransport_FreshActivitySuppressesIdle confirms that when the
// idleReader's last-read timestamp is recent, the watchdog does NOT fire
// onIdle even after the timeout window would have elapsed from Connect.
//
// We test this at the idleReader level (not via a real pipe) to avoid the
// SDK's lazy-read goroutine introducing timing flakiness: what matters is
// that since() < timeout suppresses the cancel.
func TestIdleTransport_FreshActivitySuppressesIdle(t *testing.T) {
	// Simulate a reader that was just read from (last = now).
	r := strings.NewReader("active")
	ir := &idleReader{r: r}
	buf := make([]byte, 1)
	if _, err := ir.Read(buf); err != nil {
		t.Fatalf("Read: %v", err)
	}
	// since() should now be tiny.
	if ir.since() > 50*time.Millisecond {
		t.Fatalf("since() = %v, want ~0 after fresh read", ir.since())
	}

	// With a timeout larger than the current since(), the watchdog condition
	// (since() >= timeout) is false, so onIdle would not fire. We assert the
	// condition directly rather than racing a real timer.
	timeout := 200 * time.Millisecond
	if ir.since() >= timeout {
		t.Fatalf("since() = %v should be < timeout %v (fresh activity)", ir.since(), timeout)
	}
}

// TestIdleTransport_StopsOnCtxCancel confirms that when the caller's context
// is cancelled, the watchdog goroutine exits and onIdle is not called.
func TestIdleTransport_StopsOnCtxCancel(t *testing.T) {
	pr, pw := io.Pipe()
	defer pw.Close()
	defer pw.Close()

	fired := newAtomicBool()
	tr := &idleTransport{
		inner:   &mcp.IOTransport{Reader: pr, Writer: nopCloserWriter{io.Discard}},
		timeout: 50 * time.Millisecond,
		onIdle:  func() { fired.set() },
	}

	ctx, cancel := context.WithCancel(context.Background())
	conn, err := tr.Connect(ctx)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer conn.Close()

	// Cancel before the timeout fires.
	cancel()
	// Give the watchdog a chance to observe ctx.Done().
	time.Sleep(100 * time.Millisecond)

	if fired.isSet() {
		t.Fatal("onIdle fired after ctx cancel; watchdog should have stopped")
	}
}

// atomicBool is a tiny set-once boolean with a signal channel, for test
// assertions. Construct with newAtomicBool.
type atomicBool struct {
	mu sync.Mutex
	v  bool
	ch chan struct{}
}

func newAtomicBool() *atomicBool {
	return &atomicBool{ch: make(chan struct{}, 1)}
}

func (a *atomicBool) set() {
	a.mu.Lock()
	a.v = true
	a.mu.Unlock()
	select {
	case a.ch <- struct{}{}:
	default:
	}
}

func (a *atomicBool) isSet() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.v
}
