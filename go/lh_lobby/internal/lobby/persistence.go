package lobby

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type PersistedState struct {
	Challenges        map[string]savedChallenge `json:"challenges,omitempty"`
	VerifiedAccounts  bool                      `json:"verified_accounts,omitempty"`
	Users             []UserProfile             `json:"users"`
	ProcessedReceipts []string                  `json:"processed_receipts"`
	SettledRooms      []string                  `json:"settled_rooms"`
	CupMatches        []CupMatch                `json:"cup_matches"`
	CupPredictions    []CupPrediction           `json:"cup_predictions"`
	ChampionShowcase  []ChampionShowcaseEntry   `json:"champion_showcase"`
	Puzzles           []WorkshopPuzzle          `json:"puzzles"`
}

func loadStateFile(path string) (PersistedState, error) {
	var st PersistedState
	if path == "" {
		return st, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return st, nil
		}
		return st, err
	}
	if len(raw) == 0 {
		return st, nil
	}
	err = json.Unmarshal(raw, &st)
	return st, err
}

// saveStateAtomic writes JSON to a sibling temp file, fsyncs, and atomically renames.
func saveStateAtomic(path string, st PersistedState) error {
	if path == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}
