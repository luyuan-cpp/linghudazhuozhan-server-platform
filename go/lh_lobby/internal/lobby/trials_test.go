package lobby

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestTrialSurvivesFailedStartAndAppliesOnlyOnce(t *testing.T) {
	const item = "companion_jade_panda"
	var starts []string
	battle := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload battleCreateReq
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Players) != 1 {
			t.Error("missing loadout")
			w.WriteHeader(400)
			return
		}
		starts = append(starts, payload.Players[0].CompanionID)
		if len(starts) == 1 {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write([]byte("{\"ok\":true}"))
	}))
	defer battle.Close()
	cfg := Config{SharedSecret: "test-trial-local-only", BattleInternalURL: battle.URL, StateFile: filepath.Join(t.TempDir(), "state.json")}
	s, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	var token string
	post := func(path string, payload any, status int) map[string]any {
		data, _ := json.Marshal(payload)
		r := httptest.NewRequest(http.MethodPost, "/api/v1/"+path, bytes.NewReader(data))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		var response map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &response)
		return response
	}
	token = post("auth/login", map[string]string{"user_id": "viewer", "nickname": "viewer", "platform": "pc_steam"}, 200)["token"].(string)
	trial := post("wardrobe/trial", map[string]string{"item_id": item}, 200)
	if trial["trial_item_id"] != item || trial["trial_expires_unix"] != float64(0) {
		t.Fatal("wall-clock trial")
	}
	create := func() map[string]any {
		room := post("rooms/create", map[string]string{"mode": "classic_pvp", "affix": "standard"}, 200)["room"].(map[string]any)
		return map[string]any{"room_id": room["room_id"]}
	}
	room := create()
	s.mu.Lock()
	pending, ok := s.reserveTrialsLocked(s.rooms[room["room_id"].(string)].Members)
	s.mu.Unlock()
	if !ok || len(pending) != 1 {
		t.Fatal("reservation missing")
	}
	post("rooms/start", room, 409)
	s.mu.Lock()
	s.releaseTrialsLocked(pending)
	s.mu.Unlock()
	post("rooms/start", room, 502)
	post("rooms/start", room, 200)
	post("rooms/start", room, 409)
	post("rooms/start", create(), 200)
	if len(starts) != 3 || starts[0] != item || starts[1] != item || starts[2] == item {
		t.Fatalf("wrong trial appearance: %v", starts)
	}
	reloaded, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	u := reloaded.users["viewer"]
	if u == nil || u.SingleMatchTrialItem != "" || hasString(u.OwnedItems, item) {
		t.Fatal("trial leaked after restart")
	}
}
