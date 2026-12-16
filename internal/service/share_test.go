//go:build manual

package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/portal"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
	"github.com/Pacho-Chris/gestion-empleados/internal/tunnel"
)

// TestShareLifecycleManual runs a real cloudflared quick tunnel. It is opt-in
// because it needs network access and is subject to Cloudflare rate limits.
//
//	HIP_TUNNEL_TEST=1 go test -tags manual -run TestShareLifecycleManual -v ./internal/service
func TestShareLifecycleManual(t *testing.T) {
	if os.Getenv("HIP_TUNNEL_TEST") == "" {
		t.Skip("set HIP_TUNNEL_TEST=1 to run")
	}
	dir := t.TempDir()
	st, err := store.Open(dir + "/data.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	stg, err := storage.New(dir + "/uploads")
	if err != nil {
		t.Fatal(err)
	}
	p, err := portal.New(st, stg, "127.0.0.1:8790")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	defer p.Stop()

	cfg := dir + "/cloudflared-quick.yml"
	if err := os.WriteFile(cfg, []byte("# test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tm := tunnel.New(cfg)
	svc := &ShareService{store: st, tunnel: tm, portal: p}

	state, err := svc.Create(1)
	if err != nil {
		t.Fatal(err)
	}
	if !state.Connecting {
		t.Fatalf("expected connecting state, got %+v", state)
	}

	deadline := time.Now().Add(5 * time.Minute)
	for {
		state = svc.State()
		if state.Active {
			break
		}
		if state.Error != "" {
			t.Fatal(state.Error)
		}
		if time.Now().After(deadline) {
			t.Fatal("timeout waiting for the tunnel")
		}
		time.Sleep(2 * time.Second)
	}
	if !strings.HasPrefix(state.Link, "https://") {
		t.Fatalf("bad link: %+v", state)
	}
	if !p.Sharing() {
		t.Fatal("portal should be sharing")
	}
	t.Logf("public link: %s", state.Link)

	if err := svc.StopSharing(); err != nil {
		t.Fatal(err)
	}
	if svc.State().Active || p.Sharing() {
		t.Fatal("state should be inactive after stopping")
	}
	if tm.Status().State != "stopped" {
		t.Fatalf("tunnel state = %q", tm.Status().State)
	}
}
