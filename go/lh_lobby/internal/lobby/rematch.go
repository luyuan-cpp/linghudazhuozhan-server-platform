package lobby

import (
	"encoding/json"
	"net/http"
	"time"
)

const rematchWindow = 180

func (rm *LobbyRoom) private() bool { return rm.RoomCode != "" || rm.Round > 1 }

// Called exactly once, behind the signed settlement's duplicate-room check.
func (rm *LobbyRoom) recordRound(winner int, now int64) {
	if rm.Round == 0 {
		return
	}
	rm.rematchUntil = now + rematchWindow
	switch winner {
	case 1:
		rm.JadeWins++
	case 2:
		rm.RedWins++
	default:
		rm.Draws++
	}
}

func (s *Service) sweepPartiesLocked(now int64) {
	if now < s.nextInviteSweep {
		return
	}
	for id, rm := range s.rooms {
		if rm.Status == "waiting" && rm.private() && rm.InviteExpiresAt <= now ||
			rm.Status == "finished" && rm.rematchUntil > 0 && rm.rematchUntil <= now {
			s.removeInviteLocked(rm)
			delete(s.rooms, id)
		}
	}
	s.nextInviteSweep = now + 30
}

func (s *Service) declineRematchLocked(prev *LobbyRoom) {
	prev.declined = true
	if next := s.rooms[prev.nextRoomID]; next != nil && next.Status == "waiting" {
		delete(s.rooms, next.RoomID)
	}
}

// An old room admits its players to at most one new battle. Room IDs, ready
// states, ticket issuance and settlement are independent for every round.
func (s *Service) handleRematch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		friendError(w, 405, "post required")
		return
	}
	var req struct {
		RoomID  string `json:"room_id"`
		Decline bool   `json:"decline"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil || req.RoomID == "" {
		friendError(w, 400, "missing room")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		friendError(w, 401, "login required")
		return
	}
	now := time.Now().Unix()
	s.sweepPartiesLocked(now)
	prev := s.rooms[req.RoomID]
	if prev == nil || prev.Round == 0 || !prev.hasMember(u.UserID) {
		friendError(w, 404, "party unavailable")
		return
	}
	if prev.Status != "in_battle" && prev.Status != "finished" {
		friendError(w, 409, "not a played round")
		return
	}
	if req.Decline {
		s.declineRematchLocked(prev)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if prev.declined {
		friendError(w, 409, "player left")
		return
	}
	// The final WS frame may arrive slightly before the signed HTTP callback.
	if prev.Status == "in_battle" {
		writeJSON(w, 202, map[string]bool{"ok": true, "pending": true})
		return
	}
	if !s.settledRooms[prev.RoomID] || prev.rematchUntil <= now {
		friendError(w, 409, "rematch expired")
		return
	}
	if prev.nextRoomID == "" {
		next := &LobbyRoom{
			RoomID: "lhroom_" + randHex(12), Status: "waiting", HostUserID: prev.HostUserID,
			Mode: prev.Mode, MapID: prev.MapID, Affix: prev.Affix, BotDifficulty: prev.BotDifficulty,
			Round: prev.Round + 1, JadeWins: prev.JadeWins, RedWins: prev.RedWins, Draws: prev.Draws,
			TeamRevision: prev.TeamRevision + 1, TwoVsTwo: prev.TwoVsTwo, InviteExpiresAt: prev.rematchUntil,
			Members: make([]RoomMember, len(prev.Members)), rematchJoined: make(map[string]bool),
		}
		for i, m := range prev.Members {
			member := s.users[m.UserID]
			if member == nil {
				friendError(w, 409, "roster unavailable")
				return
			}
			next.Members[i] = s.buildRoomMemberLocked(member, m.TeamID, now)
			next.Members[i].Ready = false
		}
		s.recomputeRoomSharedPerksLocked(next)
		s.rooms[next.RoomID] = next
		prev.nextRoomID = next.RoomID
	}
	next := s.rooms[prev.nextRoomID]
	if next == nil || !next.joinable() {
		friendError(w, 409, "rematch closed")
		return
	}
	for i, m := range next.Members {
		if m.UserID == u.UserID && !next.rematchJoined[u.UserID] {
			next.rematchJoined[u.UserID] = true
			next.Members[i].Ready = true
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "room": next})
}
