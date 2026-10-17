package model

import "encoding/json"

type Subject struct {
	Subject     string       `json:"subject"`
	Subscribers []Subscriber `json:"subscribers"`
	Groups      []Group      `json:"groups"`
}

type Subscriber struct {
	SessionID uint64 `json:"session"`
	ID        string `json:"id"`
}

type Group struct {
	ID          string       `json:"id"`
	Subscribers []Subscriber `json:"subscribers"`
}

func (s Subject) String() string {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return `{"error":"` + err.Error() + `"}`
	}
	return string(b)
}

func (s Subject) JSON() ([]byte, error) {
	return json.Marshal(s)
}

type Command struct {
	Name        string   `json:"command"`
	Description string   `json:"description"`
	Params      []string `json:"parameters,omitempty"`
	Optional    []string `json:"optional,omitempty"`
}

func (c Command) String() string {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return `{"error":"` + err.Error() + `"}`
	}
	return string(b)
}

func (c Command) JSON() ([]byte, error) {
	return json.Marshal(c)
}
