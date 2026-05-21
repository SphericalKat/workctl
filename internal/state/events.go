package state

type Event struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Actor     string         `json:"actor"`
	WorkID    string         `json:"work_id,omitempty"`
	CreatedAt string         `json:"created_at"`
	Payload   map[string]any `json:"payload,omitempty"`
}
