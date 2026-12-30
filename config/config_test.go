package config

import "testing"

func TestExampleFileLoads(t *testing.T) {
	if _, err := Load("../chirp.yaml"); err != nil {
		t.Fatal(err)
	}
}
