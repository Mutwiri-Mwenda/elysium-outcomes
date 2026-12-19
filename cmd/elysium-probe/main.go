// elysium-probe reports read-only connectivity evidence, never HIP-4 support.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/elysium"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"log"
	"os"
)

func main() {
	n := flag.String("network", "testnet", "mainnet or testnet")
	system := flag.Bool("system", false, "inspect documented ArbSys version at the observed block")
	flag.Parse()
	c, err := elysium.NewFromEnv(hip4.Network(*n))
	if err != nil {
		log.Fatal(err)
	}
	o, err := c.Probe(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	var output any = o
	if *system {
		sys, err := c.InspectSystem(context.Background(), o.BlockNumber)
		if err != nil {
			log.Fatal(err)
		}
		output = struct {
			Observation elysium.Observation       `json:"observation"`
			System      elysium.SystemObservation `json:"system"`
		}{o, sys}
	}
	if err = json.NewEncoder(os.Stdout).Encode(output); err != nil {
		log.Fatal(err)
	}
}
