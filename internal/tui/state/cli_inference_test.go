package state

import "testing"

func TestRouterStatusLabelHasNoListenPort(t *testing.T) {
	if got := routerStatusLabel(cliRouterStatus{Healthy: true, ListenAddr: ":8090"}); got != "running" {
		t.Fatalf("routerStatusLabel(healthy) = %q, want %q", got, "running")
	}
	if got := routerStatusLabel(cliRouterStatus{Healthy: false, ListenAddr: ":8090"}); got != "stopped" {
		t.Fatalf("routerStatusLabel(stopped) = %q, want %q", got, "stopped")
	}
}
