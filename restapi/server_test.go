package restapi

import (
	"net"
	"net/http"
	"testing"
	"time"
)

// freeAddr reserves and immediately releases an ephemeral port, returning
// its address for a test to serve on.
func freeAddr(t *testing.T) string {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserving a test address: %v", err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

// waitForServer polls addr until it answers HTTP, failing the test after a
// bound. The owning engine runs Start in a goroutine, so tests must wait
// for the listen to actually happen before exercising Stop or a restart.
func waitForServer(t *testing.T, addr string) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + addr + "/")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server at %s did not come up", addr)
}

// awaitServe blocks until the Start goroutine returns, failing the test if
// it does not. The error value is not asserted: what matters is that Stop
// closes the listener so http.Serve returns at all.
func awaitServe(t *testing.T, done <-chan error, what string) {
	t.Helper()

	select {
	case err := <-done:
		if err != nil {
			t.Logf("%s returned after Stop: %v", what, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not return after Stop: the listener was not closed", what)
	}
}

// TestStartStopRestart covers the restart lifecycle: while a server is up,
// a second Start must be refused instead of racing for the same port; Stop
// must close the serving listener so Start returns and the address is free
// for the next Start on the same address. Stop must also be safe when
// nothing is serving.
func TestStartStopRestart(t *testing.T) {
	addr := freeAddr(t)

	done := make(chan error, 1)
	go func() { done <- Start(addr, "") }()
	waitForServer(t, addr)

	if err := Start(addr, ""); err == nil {
		t.Fatal("second Start while serving = nil, want a refusal")
	}

	Stop()
	awaitServe(t, done, "Start")

	done2 := make(chan error, 1)
	go func() { done2 <- Start(addr, "") }()
	waitForServer(t, addr) // the restart proves the address was freed
	Stop()
	awaitServe(t, done2, "restarted Start")

	Stop() // no-op: safe when nothing is serving
}
