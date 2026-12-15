package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestFixtureDiscovery(t *testing.T) {
	var output bytes.Buffer
	if err := run("../../experiments/hip4", &output); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"mainnet:62958 template:binaryPrice",
		`side 0 "template:Yes" encoding=629580 coin=#629580 token=+629580 asset=100629580`,
		`side 1 "template:No" encoding=629581 coin=#629581 token=+629581 asset=100629581`,
		"perp=xyz:XYZ100 threshold=26460 time=2026-12-14T21:00:00Z",
		"testnet:17209 template:sportsContestDraw",
		"template semantics left uninterpreted",
		`question 1283 role=named template="sportsContestResult" fields=10`,
		"historical reference 17208 has no definition",
		"historical reference 17210 has no definition",
	} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("example missing %q in:\n%s", expected, output.String())
		}
	}
}
