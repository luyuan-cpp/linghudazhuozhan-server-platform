package lobby

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestChallengeLifecycle(t *testing.T) {
	s, h, post, login, jobs, cfg := challengeFixture(t)
	host := login("a")
	const api = "workshop/challenges"
	post("", api, data{"action": "menu"}, 401)
	preset := Challenge{Title: "青竹奇阵", Seconds: 90, Difficulty: "normal", Persona: "trickster", Affix: "chain_fire", Banter: true}
	save := func(c Challenge, status int) data {
		return post(host, api, data{"action": "save", "template": c}, status)
	}
	invalid := preset
	invalid.Seconds = 500
	save(invalid, 400)
	invalid = preset
	invalid.Title = "<b>名</b>"
	save(invalid, 400)
	first := save(preset, 200)["challenge"].(data)
	code := first["code"].(string)
	if len(code) != 6 || save(preset, 200)["challenge"].(data)["code"] != code {
		t.Fatal("retry split")
	}
	menu := post(host, api, data{"action": "menu"}, 200)["challenges"].([]any)
	if len(menu) != 3 {
		t.Fatal("own template and official puzzles")
	}
	puzzle := menu[1].(data)
	puzzleCode := puzzle["code"].(string)
	s, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	*h = s.Handler()
	guest, other := login("b"), login("c")
	host = login("a")
	if len(post(guest, api, data{"action": "menu"}, 200)["challenges"].([]any)) != 2 {
		t.Fatal("private presets listed")
	}
	post(guest, api, data{"action": "remove", "code": code}, 404)
	if post(guest, "rooms/lookup", data{"room_code": code}, 200)["challenge"].(data)["title"] != preset.Title {
		t.Fatal("lost code")
	}
	post(guest, "rooms/create", data{"challenge_code": puzzleCode}, 404)
	post(guest, "workshop/play", data{"challenge_code": puzzleCode}, 200)
	job := <-jobs
	if job.PuzzleID != puzzle["puzzle_id"] || job.PuzzleSpecRev != 1 || job.BubbleLimit != 4 {
		t.Fatal("wrong board")
	}
	s.puzzles[job.PuzzleID].SpecRevision++
	post(guest, "workshop/play", data{"challenge_code": puzzleCode}, 404)
	post(host, "rooms/create", data{"challenge_code": code, "two_vs_two": true}, 400)
	solo := post(host, "rooms/create", data{"challenge_code": code}, 200)["room"].(data)
	post(guest, "rooms/join", data{"room_id": solo["room_id"]}, 404)
	post(host, "rooms/start", data{"room_id": solo["room_id"]}, 200)
	if job = <-jobs; len(job.Players) != 1 || job.Practice.Code != code {
		t.Fatal("solo")
	}
	rm := post(host, "rooms/create", data{"challenge_code": code, "friend_room": true, "affix": "treasure_drop", "bot_difficulty": "master"}, 200)["room"].(data)
	if rm["room_code"] == code || rm["affix"] != preset.Affix || rm["bot_difficulty"] != preset.Difficulty {
		t.Fatal("rules changed")
	}
	id := rm["room_id"].(string)
	room := data{"room_id": id, "ready": true}
	post(host, "rooms/start", room, 409)
	post(guest, "rooms/join", data{"room_code": rm["room_code"]}, 200)
	post(other, "rooms/join", data{"room_code": rm["room_code"]}, 409)
	post(guest, "rooms/ready", room, 200)
	post(host, "rooms/start", room, 200)
	job = <-jobs
	if len(job.Players) != 2 || job.Players[1].TeamID != 1 || job.Practice.Code != code {
		t.Fatal("bad duo")
	}
	uid := job.Players[0].UserID
	before := *s.users[uid]
	raw, _ := json.Marshal(SettlementPayload{RoomID: id, Mode: "classic_pvp", WinnerTeam: 1, Players: []SettlementPlayer{{UserID: uid, Won: true, CoinsEarned: 9000}}})
	req := httptest.NewRequest("POST", "/internal/settlement", bytes.NewReader(raw))
	req.Header.Set("X-LH-Signature", signBytes(cfg.SharedSecret, raw))
	w := httptest.NewRecorder()
	(*h).ServeHTTP(w, req)
	if w.Code != 200 || s.users[uid].CosmeticCoins != before.CosmeticCoins || s.users[uid].MatchesPlayed != before.MatchesPlayed {
		t.Fatal("practice granted rewards")
	}
	post(host, api, data{"action": "remove", "code": code}, 200)
	post(other, "rooms/lookup", data{"room_code": code}, 404)
}

type data = map[string]any

func challengeFixture(t *testing.T) (*Service, *http.Handler, func(string, string, any, int) data, func(string) string, chan battleCreateReq, Config) {
	jobs := make(chan battleCreateReq, 4)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req battleCreateReq
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			t.Error("bad job")
		}
		jobs <- req
		writeJSON(w, 200, data{"ok": true})
	}))
	t.Cleanup(mock.Close)
	cfg := Config{SharedSecret: "test-only-workshop", BattleInternalURL: mock.URL, StateFile: filepath.Join(t.TempDir(), "state.json")}
	s, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	post := func(tok, path string, body any, status int) data {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "/api/v1/"+path, bytes.NewReader(b))
		if tok != "" {
			r.Header.Set("Authorization", "Bearer "+tok)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s status %d want %d", path, w.Code, status)
		}
		var out data
		if json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal("response")
		}
		return out
	}
	login := func(name string) string {
		return post("", "auth/login", data{"platform": "pc_steam", "user_id": name, "nickname": name}, 200)["token"].(string)
	}
	return s, &h, post, login, jobs, cfg

}

func TestEditorLifecycle(t *testing.T) {
	_, h, post, login, jobs, cfg := challengeFixture(t)
	host, guest := login("author"), login("friend")
	post("", "workshop/mine", data{}, 401)
	mine := func(token string) []any { return post(token, "workshop/mine", data{}, 200)["puzzles"].([]any) }
	draft := data{"title": "竹林小阵", "spec_revision": 0, "bubble_limit": 2, "crates": []GridCoord{{X: 3, Y: 1}}}
	for _, bad := range [][]GridCoord{{{X: 3, Y: 1}}, {{X: 1, Y: 1}}, {{X: 1, Y: 4}, {X: 1, Y: 4}}} {
		draft["walls"] = bad
		post(host, "workshop/save", draft, 400)
	}
	draft["walls"] = []GridCoord{{X: 4, Y: 5}}
	saved := post(host, "workshop/save", draft, 200)["puzzle"].(data)
	pid := saved["puzzle_id"].(string)
	if len(mine(guest)) != 0 || mine(host)[0].(data)["challenge_code"] != "" {
		t.Fatal("draft leaked")
	}
	verify := data{"puzzle_id": pid, "is_author_verify": true, "spec_revision": 1}
	post(guest, "workshop/play", verify, 403)
	post(guest, "workshop/play", data{"puzzle_id": pid}, 403)
	post(host, "workshop/play", verify, 200)
	v := <-jobs
	uid := v.Players[0].UserID
	if !v.IsAuthorVerify || v.PuzzleSpecRev != 1 || v.BubbleLimit != 2 {
		t.Fatal("invalid verification room")
	}
	settle := func(room string, won bool) {
		b, _ := json.Marshal(SettlementPayload{Mode: "workshop_puzzle", RoomID: room, PuzzleID: pid, PuzzleSpecRev: 1, IsAuthorVerify: true, Players: []SettlementPlayer{{UserID: uid, Won: won}}})
		r := httptest.NewRequest("POST", "/internal/settlement", bytes.NewReader(b))
		r.Header.Set("X-LH-Signature", signBytes(cfg.SharedSecret, b))
		w := httptest.NewRecorder()
		(*h).ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("settlement %d", w.Code)
		}
	}
	settle(v.RoomID, false)
	if mine(host)[0].(data)["status"] != "draft" {
		t.Fatal("loss published")
	}
	post(host, "workshop/play", verify, 200)
	settle((<-jobs).RoomID, true)
	share := mine(host)[0].(data)["challenge_code"].(string)
	if len(share) != 6 || mine(host)[0].(data)["challenge_code"] != share {
		t.Fatal("unstable code")
	}
	post(guest, "workshop/play", data{"challenge_code": share}, 200)
	played := <-jobs
	if played.IsAuthorVerify || played.PuzzleID != pid || played.PuzzleSpecRev != 1 {
		t.Fatal("wrong challenge")
	}
	draft["puzzle_id"] = pid
	draft["spec_revision"] = 1
	post(guest, "workshop/save", draft, 403)
	post(host, "workshop/save", draft, 200)
	post(host, "workshop/save", draft, 409)
	post(host, "workshop/play", verify, 409)
	settle("late_win", true)
	if mine(host)[0].(data)["status"] != "draft" {
		t.Fatal("late win republished revision")
	}
	post(guest, "workshop/play", data{"challenge_code": share}, 404)
	post(guest, "rooms/lookup", data{"room_code": share}, 404)
}
