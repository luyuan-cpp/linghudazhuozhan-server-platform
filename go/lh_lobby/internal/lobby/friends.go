package lobby

import (
	"crypto/rand"
	"encoding/json"
	"math/big"
	"net/http"
	"strconv"
	"time"
)

func friendError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "message": msg})
}

func (rm *LobbyRoom) hasMember(id string) bool {
	for _, m := range rm.Members {
		if m.UserID == id {
			return true
		}
	}
	return false
}

func (rm *LobbyRoom) joinable() bool {
	return rm.Status == "waiting" && (!rm.private() || time.Now().Unix() < rm.InviteExpiresAt)
}

func (s *Service) removeInviteLocked(rm *LobbyRoom) {
	if s.invites[rm.RoomCode] == rm {
		delete(s.invites, rm.RoomCode)
	}
}

// The short code only admits guests to the waiting room. It is never a battle ticket.
func (s *Service) assignInviteLocked(rm *LobbyRoom, now int64) bool {
	s.sweepPartiesLocked(now)
	code := s.newCodeLocked()
	if code == "" {
		return false
	}
	rm.RoomCode = code
	rm.InviteExpiresAt = now + 900
	s.invites[code] = rm
	return true
}

// Temporary invitations and saved challenges share one unambiguous keypad.
func (s *Service) newCodeLocked() string {
	for i := 0; i < 32; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(900000))
		if err != nil {
			return ""
		}
		code := strconv.Itoa(100000 + int(n.Int64()))
		if _, reserved := s.challenges[code]; !reserved && s.invites[code] == nil {
			return code
		}
	}
	return ""
}

func (s *Service) handleRoomQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		friendError(w, 405, "post required")
		return
	}
	var req struct {
		RoomID   string `json:"room_id"`
		RoomCode string `json:"room_code"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		friendError(w, 400, "bad request")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		friendError(w, 401, "login required")
		return
	}
	if r.URL.Path == "/api/v1/rooms/lookup" {
		if c, ok := s.challengeLocked(req.RoomCode); ok {
			writeJSON(w, 200, map[string]any{"ok": true, "challenge": c})
			return
		}
		rm := s.invites[req.RoomCode]
		if rm == nil || !rm.joinable() {
			friendError(w, 404, "invitation unavailable")
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "room": map[string]any{
			"two_vs_two": rm.TwoVsTwo, "practice": rm.Practice,
			"room_id": rm.RoomID, "room_code": rm.RoomCode, "map_id": rm.MapID, "mode": rm.Mode,
		}})
		return
	}
	rm := s.rooms[req.RoomID]
	if rm == nil || !rm.hasMember(u.UserID) || (rm.Status == "waiting" && !rm.joinable()) {
		friendError(w, 404, "room unavailable")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "room": rm})
}

func (rm *LobbyRoom) resetSquadReady() {
	if !rm.TwoVsTwo {
		return
	}
	rm.TeamRevision++
	for i, m := range rm.Members {
		rm.Members[i].Ready = m.UserID == rm.HostUserID
	}
}

func (rm *LobbyRoom) validTeams() bool {
	if len(rm.Members) != 4 || rm.Members[0].UserID != rm.HostUserID || rm.Members[0].TeamID != 1 {
		return false
	}
	var count [3]int
	for _, m := range rm.Members {
		if m.TeamID != 1 && m.TeamID != 2 {
			return false
		}
		count[m.TeamID]++
	}
	return count[1] == 2 && count[2] == 2
}

func (s *Service) handleRoomPartner(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		friendError(w, 405, "post required")
		return
	}
	var req struct {
		RoomID       string `json:"room_id"`
		PartnerID    string `json:"partner_id"`
		TeamRevision int    `json:"team_revision"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		friendError(w, 400, "bad request")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		friendError(w, 401, "login required")
		return
	}
	rm := s.rooms[req.RoomID]
	if rm == nil || rm.HostUserID != u.UserID {
		friendError(w, 403, "host required")
		return
	}
	if rm.Round > 1 || !rm.TwoVsTwo || !rm.joinable() || !rm.validTeams() || req.TeamRevision != rm.TeamRevision {
		friendError(w, 409, "teams unavailable")
		return
	}
	if req.PartnerID == u.UserID || !rm.hasMember(req.PartnerID) {
		friendError(w, 400, "select another member")
		return
	}
	changed := false
	for i, m := range rm.Members {
		team := 2
		if m.UserID == rm.HostUserID || m.UserID == req.PartnerID {
			team = 1
		}
		changed = changed || m.TeamID != team
		rm.Members[i].TeamID = team
	}
	if changed {
		rm.resetSquadReady()
	}
	writeJSON(w, 200, map[string]any{"ok": true, "room": rm})
}

func (s *Service) handleTutorial(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		friendError(w, 405, "post required")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		friendError(w, 401, "login required")
		return
	}
	if !u.TutorialDone {
		u.TutorialDone = true
		if s.persistLocked() != nil {
			u.TutorialDone = false
			friendError(w, 503, "save failed")
			return
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "tutorial_done": true})
}
