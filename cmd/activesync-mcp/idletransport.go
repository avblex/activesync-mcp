package main

import (
	"context"
	"io"
	"os"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// idleTransport wraps an mcp.Transport (typically *mcp.StdioTransport) and
// arranges for `onIdle` to be called after the given idle period — i.e. when
// no bytes have been *received* on stdin for `timeout`. This prevents
// orphaned serve processes from holding a state.db slot forever when their
// MCP client (Claude Code, Claude Desktop, …) died without closing the stdio
// pipe.
//
// Implementation note: we do NOT wrap mcp.Connection (its Read returns an
// internal SDK type we cannot name from outside the module). Instead we feed
// os.Stdin through an idleReader into an mcp.IOTransport, so the SDK's
// framing is unchanged but we can observe inbound traffic. A watchdog
// goroutine calls onIdle once the deadline elapses with no reads.
type idleTransport struct {
	inner   mcp.Transport
	timeout time.Duration
	onIdle  func() // called once when idle timeout fires; typically cancels ctx
}

// idleReader is an io.ReadCloser that records the time of the last successful
// Read so a watchdog can detect idleness.
type idleReader struct {
	r    io.Reader
	mu   sync.Mutex
	last time.Time
}

func (ir *idleReader) Read(p []byte) (int, error) {
	n, err := ir.r.Read(p)
	if err == nil && n > 0 {
		ir.mu.Lock()
		ir.last = time.Now()
		ir.mu.Unlock()
	}
	return n, err
}

func (ir *idleReader) since() time.Duration {
	ir.mu.Lock()
	defer ir.mu.Unlock()
	if ir.last.IsZero() {
		// Never read: treat as idle since "forever" so the watchdog fires
		// on its first tick.
		return time.Duration(1) << 62
	}
	return time.Since(ir.last)
}

// Close satisfies io.ReadCloser. We do not close the underlying reader —
// the SDK's IOTransport.Close handles teardown, and closing os.Stdin here
// would be redundant.
func (ir *idleReader) Close() error { return nil }

// Connect implements mcp.Transport. It delegates framing to an IOTransport
// fed by an idleReader wrapping os.Stdin, and starts a watchdog that fires
// onIdle after `timeout` of no inbound bytes.
func (t *idleTransport) Connect(ctx context.Context) (mcp.Connection, error) {
	ir := &idleReader{r: os.Stdin}
	conn, err := (&mcp.IOTransport{
		Reader: ir,
		Writer: nopCloserWriter{os.Stdout},
	}).Connect(ctx)
	if err != nil {
		return nil, err
	}

	// Watchdog: fire onIdle once `timeout` elapses with no inbound byte.
	// We also stop watching when the caller's ctx is done (normal shutdown).
	go func() {
		timer := time.NewTimer(t.timeout)
		defer timer.Stop()
		for {
			select {
			case <-timer.C:
				if ir.since() >= t.timeout {
					t.onIdle()
					return
				}
				timer.Reset(t.timeout)
			case <-ctx.Done():
				return
			}
		}
	}()

	return conn, nil
}

// nopCloserWriter is a trivial io.WriteCloser so we can hand os.Stdout to
// IOTransport without extra Close semantics.
type nopCloserWriter struct{ io.Writer }

func (nopCloserWriter) Close() error { return nil }
