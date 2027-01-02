package lobby

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestRematchConsentAndScoring(t *testing.T) {
	battle := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]bool{"ok": true}) }))
	defer battle.Close()
	cfg := Config{SharedSecret: "test-only-rematch", BattleInternalURL: battle.URL, StateFile: filepath.Join(t.TempDir(), "state.json")}
	s, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	type data = map[string]any
	post := func(token, route string, body data, status int) data {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "/api/v1/"+route, bytes.NewReader(b))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Errorf("%s status %d want %d", route, w.Code, status)
			return nil
		}
		var out data
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Error(err)
		}
		return out
	}
	settle := func(id string, winner int) {
		raw, _ := json.Marshal(SettlementPayload{RoomID: id, WinnerTeam: winner})
		r := httptest.NewRequest("POST", "/internal/settlement", bytes.NewReader(raw))
		r.Header.Set("X-LH-Signature", signBytes(cfg.SharedSecret, raw))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal("settlement", w.Code)
		}
	}
	var tokens []string
	for _, name := range []string{"host", "guest", "ally", "rival", "outsider"} {
		tokens = append(tokens, post("", "auth/login", data{"platform": "pc_steam", "user_id": name, "nickname": name}, 200)["token"].(string))
	}
	host := tokens[0]
	original := post(host, "rooms/create", data{"friend_room": true, "two_vs_two": true, "map_id": "pig"}, 200)["room"].(data)
	id := original["room_id"].(string)
	prev := s.rooms[id]
	body := data{"room_id": id}
	post(host, "rooms/rematch", body, 409)
	for _, tok := range tokens[1:4] {
		post(tok, "rooms/join", data{"room_code": prev.RoomCode}, 200)
	}
	post(host, "rooms/partner", data{"room_id": id, "partner_id": prev.Members[3].UserID, "team_revision": prev.TeamRevision}, 200)
	for _, tok := range tokens[1:4] {
		post(tok, "rooms/ready", data{"room_id": id, "team_revision": prev.TeamRevision, "ready": true}, 200)
	}
	post(host, "rooms/start", body, 200)
	if post(host, "rooms/rematch", body, 202)["pending"] != true || prev.nextRoomID != "" {
		t.Fatal("pre-settlement vote")
	}
	settle(id, 1)
	settle(id, 1)
	if prev.JadeWins != 1 {
		t.Fatal("double counting")
	}
	post(tokens[4], "rooms/rematch", body, 404)
	var wg sync.WaitGroup
	ids := make(chan string, 6)
	for _, tok := range []string{tokens[1], tokens[2], tokens[3], tokens[1], tokens[2], tokens[3]} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out := post(tok, "rooms/rematch", body, 200)
			if out != nil {
				ids <- out["room"].(data)["room_id"].(string)
			}
		}()
	}
	wg.Wait()
	close(ids)
	next := s.rooms[prev.nextRoomID]
	if next == nil || next.RoomID == id || next.Round != 2 || next.MapID != "pig" || next.Members[0].Ready || !next.validTeams() || next.JadeWins != 1 || next.FireworkCount != 0 {
		t.Fatal("wrong start state")
	}
	for seen := range ids {
		if seen != next.RoomID {
			t.Fatal("split lobby")
		}
	}
	for i, m := range prev.Members {
		if m.UserID != next.Members[i].UserID || m.TeamID != next.Members[i].TeamID || !m.Ready {
			t.Fatal("changed original roster")
		}
	}
	newID := data{"room_id": next.RoomID}
	if len(post("", "rooms/list", nil, 200)["rooms"].([]any)) != 0 {
		t.Fatal("rematch leaked")
	}
	post(tokens[4], "rooms/join", newID, 404)
	post(host, "rooms/ready", data{"room_id": next.RoomID, "team_revision": next.TeamRevision, "ready": true}, 409)
	post(host, "rooms/start", newID, 409)
	post(host, "rooms/rematch", body, 200)
	post(host, "rooms/partner", data{"room_id": next.RoomID, "team_revision": next.TeamRevision, "partner_id": prev.Members[1].UserID}, 409)
	ready := data{"room_id": next.RoomID, "team_revision": next.TeamRevision, "ready": false}
	post(tokens[1], "rooms/ready", ready, 200)
	post(tokens[1], "rooms/rematch", body, 200)
	post(host, "rooms/start", newID, 409)
	ready["ready"] = true
	post(tokens[1], "rooms/ready", ready, 200)
	post(host, "rooms/start", newID, 200)
	post(host, "rooms/rematch", body, 409)
	post(tokens[1], "rooms/reconnect", body, 404)
	settle(next.RoomID, 2)
	post(tokens[2], "rooms/rematch", newID, 200)
	third := s.rooms[next.nextRoomID]
	if third.Round != 3 || third.JadeWins != 1 || third.RedWins != 1 {
		t.Fatal("series did not carry")
	}
	post(tokens[3], "rooms/rematch", data{"room_id": next.RoomID, "decline": true}, 200)
	if s.rooms[next.nextRoomID] != nil {
		t.Fatal("decline left a lobby")
	}
	post(host, "rooms/rematch", newID, 409)
}

func TestRematchTimeoutAndDraw(t *testing.T) {
	now := time.Now().Unix()
	prev := &LobbyRoom{RoomID: "prev", Round: 1, Status: "finished", RoomCode: "123456"}
	prev.recordRound(0, now)
	if prev.Draws != 1 || prev.JadeWins != 0 || prev.RedWins != 0 {
		t.Fatal("draw counted as win")
	}
	next := &LobbyRoom{RoomID: "next", Round: 2, Status: "waiting", InviteExpiresAt: now + rematchWindow}
	other := &LobbyRoom{RoomID: "current", Round: 3, Status: "in_battle", InviteExpiresAt: now - 1}
	s := &Service{rooms: map[string]*LobbyRoom{"prev": prev, "next": next, "current": other}}
	s.sweepPartiesLocked(now + rematchWindow)
	if len(s.rooms) != 1 || s.rooms["current"] == nil {
		t.Fatal("cleanup must preserve active battles")
	}
}
