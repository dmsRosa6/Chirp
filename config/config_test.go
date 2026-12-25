package config

import "testing"

func TestExampleFileLoads(t *testing.T) {
	cfg, err := Load("../chirp_config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if *cfg != *Defaults() {
		t.Fatalf("example differs from defaults: %+v", cfg)
	}
}
