package server

import (
	"context"
	"testing"
)

// newTestServer builds a Server and registers Shutdown with the test cleanup
// stack.
//
// Server.New starts background loops that write under its data dirs (cleanup
// worker, task-archive worker, preview conversion, engine task loops). Without a
// joined stop they race t.TempDir's RemoveAll cleanup and the test fails with
// "TempDir RemoveAll cleanup: directory not empty". Shutdown is registered after
// the temp dirs passed in were created, so LIFO cleanup runs it before their
// removal.
func newTestServer(t *testing.T, ctx context.Context, m *Manager, skillDir, dataDir, keyDir string) *Server {
	t.Helper()
	s := New(ctx, m, skillDir, dataDir, keyDir)
	t.Cleanup(s.Shutdown)
	return s
}
