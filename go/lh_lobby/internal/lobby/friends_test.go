package lobby

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"testing"
)

func TestInviteLifecycle(t *testing.T) {
	battle := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"ok":true}`)) }))
	defer battle.Close()
	cfg := Config{SharedSecret: "test-only-friends", BattleInternalURL: battle.URL, StateFile: filepath.Join(t.TempDir(), "state.json")}
	s, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	type data = map[string]any
	post := func(tok, path string, body data, status int) data {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "/api/v1/"+path, bytes.NewReader(b))
		if tok != "" {
			r.Header.Set("Authorization", "Bearer "+tok)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s returned %d, expected %d", path, w.Code, status)
		}
		var out data
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	login := func(name string) data {
		return post("", "auth/login", data{"platform": "pc_steam", "user_id": name, "nickname": name}, 200)
	}
	host := login("host")["token"].(string)
	guest := login("guest")["token"].(string)
	outsider := login("outsider")["token"].(string)
	t.Run("strict teams", func(t *testing.T) {
		post(host, "rooms/create", data{"two_vs_two": true}, 400)
		post(host, "rooms/create", data{"two_vs_two": true, "friend_room": true, "mode": "coop_expedition", "map_id": "exploration"}, 400)
		rm := post(host, "rooms/create", data{"two_vs_two": true, "friend_room": true}, 200)["room"].(data)
		invite := data{"room_code": rm["room_code"]}
		id := data{"room_id": rm["room_id"]}
		fourth := login("fourth")["token"].(string)
		post(guest, "rooms/join", invite, 200)
		post(host, "rooms/start", id, 409)
		post(guest, "rooms/ready", id, 409)
		post(outsider, "rooms/join", invite, 200)
		room := post(fourth, "rooms/join", invite, 200)["room"].(data)
		rev := room["team_revision"]
		ready := data{"room_id": id["room_id"], "ready": true, "team_revision": rev}
		post(guest, "rooms/ready", ready, 200)
		selectGuest := data{"room_id": id["room_id"], "team_revision": rev, "partner_id": "unknown"}
		post(host, "rooms/partner", selectGuest, 400)
		selectGuest["partner_id"] = room["members"].([]any)[1].(data)["user_id"]
		post(guest, "rooms/partner", selectGuest, 403)
		room = post(host, "rooms/partner", selectGuest, 200)["room"].(data)
		for i, entry := range room["members"].([]any) {
			m := entry.(data)
			if m["team_id"] != float64(i/2+1) || m["ready"] != (i == 0) {
				t.Fatal("incorrect partners or stale readiness")
			}
		}
		post(guest, "rooms/ready", ready, 409)
		ready["team_revision"] = room["team_revision"]
		post(guest, "rooms/ready", ready, 200)
		post(fourth, "rooms/leave", id, 200)
		post(host, "rooms/start", id, 409)
		room = post(fourth, "rooms/join", invite, 200)["room"].(data)
		post(guest, "rooms/ready", ready, 409)
		ready["team_revision"] = room["team_revision"]
		for _, tok := range []string{guest, outsider, fourth} {
			post(tok, "rooms/ready", ready, 200)
		}
		post(host, "rooms/start", id, 200)
		post(host, "rooms/partner", selectGuest, 409)
	})
	create := func() data { return post(host, "rooms/create", data{"friend_room": true}, 200)["room"].(data) }
	rm := create()
	code := rm["room_code"].(string)
	if !regexp.MustCompile("^[1-9][0-9]{5}$").MatchString(code) {
		t.Fatal("bad code")
	}
	id := data{"room_id": rm["room_id"]}
	invite := data{"room_code": code}
	if len(post("", "rooms/list", nil, 200)["rooms"].([]any)) != 0 {
		t.Fatal("private room visible")
	}
	post(host, "rooms/start", id, 409)
	post(guest, "rooms/status", id, 404)
	post(guest, "rooms/join", id, 404)
	post(guest, "rooms/lookup", data{"room_code": "000000"}, 404)
	if post(guest, "rooms/lookup", invite, 200)["room"].(data)["members"] != nil {
		t.Fatal("leaked members")
	}
	post(guest, "rooms/join", data{"room_code": code, "room_id": "wrong"}, 404)
	post(guest, "rooms/join", invite, 200)
	if len(post(guest, "rooms/join", invite, 200)["room"].(data)["members"].([]any)) != 2 {
		t.Fatal("duplicate member")
	}
	post(host, "rooms/start", id, 409)
	post(outsider, "rooms/ready", id, 403)
	post(guest, "rooms/start", id, 403)
	s.invites[code].FireworkCount = maxFireworksPerRoom
	post(guest, "rooms/ready", data{"room_id": rm["room_id"], "ready": true}, 200)
	post(host, "rooms/start", id, 200)
	post(guest, "rooms/lookup", invite, 404)
	post(guest, "rooms/leave", id, 409)
	if post(guest, "rooms/status", id, 200)["room"].(data)["status"] != "in_battle" {
		t.Fatal("no battle")
	}
	post(guest, "rooms/reconnect", id, 200)
	next := create()
	post(host, "rooms/leave", data{"room_id": next["room_id"]}, 200)
	post(outsider, "rooms/lookup", data{"room_code": next["room_code"]}, 404)
	expired := create()
	s.invites[expired["room_code"].(string)].InviteExpiresAt = 1
	post(outsider, "rooms/join", data{"room_code": expired["room_code"]}, 404)
	post("", "tutorial/complete", nil, 401)
	for i := 0; i < 2; i++ {
		post(guest, "tutorial/complete", nil, 200)
	}
	restored, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h = restored.Handler()
	if login("guest")["profile"].(data)["tutorial_done"] != true || login("host")["profile"].(data)["tutorial_done"] != false {
		t.Fatal("guide save not scoped to profile")
	}
}
