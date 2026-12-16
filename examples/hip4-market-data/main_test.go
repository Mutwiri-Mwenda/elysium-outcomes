package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixtureMarketData(t *testing.T) {
	var output bytes.Buffer
	if err := run(&output, filepath.Join("..", "..", "experiments", "hip4")); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"mainnet \"template:Yes\" #629580",
		"mainnet \"template:No\" #629581",
		"midpoint=0.548685 spread=0.08647 relative=0.157595 bid quantity=37677 bid notional=354.10289",
		"midpoint=0.452995 spread=0.08717 relative=0.192430 bid quantity=37438 bid notional=192.80784",
		"mainnet balance +14750 outcome=1475 side=0 total=12.0 held=0.0 total less hold=12",
		"mainnet balance +14751 outcome=1475 side=1 total=1.0 held=0.0 total less hold=1",
		"mainnet settlement 29900 fraction=1.0 complement=0",
		"testnet settlement 17209 absent, lifecycle unknown",
		"mainnet offline trades=10 first coin=#14911 first notional=126.98492",
		"Recent trades unavailable",
		"without cryptographic authentication",
	} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("missing %q from output:\n%s", expected, &output)
		}
	}
}
