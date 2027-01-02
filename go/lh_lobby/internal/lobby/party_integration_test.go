package lobby

import (
	"net"
	"net/http"
	"os"
	"testing"
	"time"
)

// Opt-in acceptance fixture for two independent live clients. The harness owns the
// marker and removes it after both peers have seen the final frame.
func TestLiveParty(t *testing.T) {
	marker := os.Getenv("LH_PARTY_TEST_MARKER")
	if marker == "" {
		t.Skip("requires a live pair of clients")
	}
	secret := os.Getenv("LH_PARTY_TEST_SECRET")
	if len(secret) < 24 {
		t.Fatal("missing ephemeral test secret")
	}
	s, err := NewService(Config{SharedSecret: secret, BattleInternalURL: "http://127.0.0.1:19500", BattlePublicWSURL: "ws://127.0.0.1:19500", PublicSelfURL: "http://127.0.0.1:19480", StateFile: t.TempDir() + "/state.json"})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:19480")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	defer srv.Close()
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Serve(listener) }()
	four := os.Getenv("LH_PARTY_FOUR") == "1"
	observed, rematched := false, false
	for {
		select {
		case err := <-stopped:
			t.Fatal(err)
		case <-time.After(100 * time.Millisecond):
		}
		s.mu.Lock()
		for _, room := range s.rooms {
			if four && (!room.TwoVsTwo || !room.validTeams() || room.Status != "finished") {
				continue
			}
			if s.settledRooms[room.RoomID] {
				observed = observed || (len(room.Members) >= 2 && room.RoomCode != "")
				rematched = rematched || (room.Round == 2 && room.JadeWins == 1 && room.RedWins == 1)
			}
		}
		s.mu.Unlock()
		if _, err := os.Stat(marker); os.IsNotExist(err) {
			break
		}
	}
	if four && !rematched {
		t.Fatal("missing signed second settlement or wrong series score")
	}
	if !observed {
		t.Fatal("no settled friend match")
	}
}
