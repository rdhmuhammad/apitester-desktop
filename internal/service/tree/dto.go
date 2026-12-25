package tree

type RequestTree struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Item     []RequestTree `json:"item,omitempty"`
	IsActive bool          `json:"isActive"`
	Method   string        `json:"method,omitempty"`
	Type     string        `json:"type,omitempty"`
	Category string        `json:"category"`
	BodyMode string        `json:"bodyMode,omitempty"`
}
