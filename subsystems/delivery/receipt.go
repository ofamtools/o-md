package delivery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"time"
)

type Receipt struct {
	key, docPath, payloadHash string
	noteIDs                   []string
	deliveredAt               string
}

func NewReceipt(plan Plan) Receipt {
	ids := append([]string(nil), plan.NoteIDs...)
	slices.Sort(ids)
	payload := sha256.Sum256([]byte(plan.Prompt))
	hash := hex.EncodeToString(payload[:])
	tuple, _ := json.Marshal([]any{plan.Path, ids, hash})
	key := sha256.Sum256(tuple)
	return Receipt{key: hex.EncodeToString(key[:]), docPath: plan.Path, noteIDs: ids, payloadHash: hash, deliveredAt: time.Now().UTC().Format(time.RFC3339Nano)}
}
func (r Receipt) Key() string { return r.key }
func (r Receipt) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"key": r.key, "docPath": r.docPath, "noteIDs": r.noteIDs, "payloadHash": r.payloadHash, "deliveredAt": r.deliveredAt})
}
