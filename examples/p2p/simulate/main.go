// Command simulate prints made-up gossip observations for examples/p2p:
//
//	go run ./examples/p2p/simulate | infrawalk serve examples/p2p --live - --live-ttl 15s
//
// Validator C only ever answers (one direction), Validator D goes silent
// after ten seconds, and short-lived peers that are not on the map come and go.
package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"time"

	"github.com/catchmeif404/infrawalk/internal/live"
)

const (
	validatorA = "demo-peer-validator-a"
	validatorB = "demo-peer-validator-b"
	validatorC = "demo-peer-validator-c"
	validatorD = "demo-peer-validator-d"
	seed       = "demo-peer-seed-1"
)

func main() {
	out := json.NewEncoder(os.Stdout)
	begin := time.Now()
	for {
		links := [][2]string{
			{validatorA, validatorB}, {validatorB, validatorA},
			{validatorA, seed}, {seed, validatorA}, {validatorB, seed}, {seed, validatorB},
			{validatorA, validatorC},
			{fmt.Sprintf("203.0.113.%d:%d", rand.IntN(254)+1, 40000+rand.IntN(9999)), seed},
		}
		if time.Since(begin) < 10*time.Second {
			links = append(links, [2]string{validatorD, seed}, [2]string{seed, validatorD})
		}
		for _, l := range links {
			if err := out.Encode(live.Observation{At: time.Now(), From: l[0], To: l[1], Kind: "gossip", Source: "simulator"}); err != nil {
				return
			}
		}
		time.Sleep(time.Second)
	}
}
