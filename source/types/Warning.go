package types

type Warning struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Remote  string `json:"remote,omitempty"`
	Details string `json:"details,omitempty"`
	Source  string `json:"source,omitempty"`
}
