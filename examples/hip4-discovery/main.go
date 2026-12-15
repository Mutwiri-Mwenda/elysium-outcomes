// hip4-discovery demonstrates the public SDK using repository fixtures over
// localhost. Run from the repository root with go run ./examples/hip4-discovery.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

func main() {
	fixtures := flag.String("fixtures", "experiments/hip4", "directory containing historical HIP-4 fixtures")
	flag.Parse()
	if err := run(*fixtures, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(fixtures string, out io.Writer) error {
	limiter, err := hip4.NewRateLimiter(hip4.DefaultRateLimitConfig())
	if err != nil {
		return err
	}
	var report strings.Builder
	for _, example := range []struct {
		network hip4.Network
		id      hip4.OutcomeID
	}{
		{hip4.Mainnet, 62958},
		{hip4.Testnet, 17209},
	} {
		if err := describeFixture(fixtures, example.network, example.id, limiter, &report); err != nil {
			return err
		}
	}
	_, err = io.WriteString(out, report.String())
	return err
}

func describeFixture(fixtures string, network hip4.Network, id hip4.OutcomeID, limiter *hip4.RateLimiter, report *strings.Builder) error {
	fixture, err := os.ReadFile(filepath.Join(fixtures, string(network)+"-outcome-meta.json"))
	if err != nil {
		return err
	}
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128))
		if err != nil || r.Method != http.MethodPost || r.URL.Path != "/info" || string(body) != `{"type":"outcomeMeta"}` {
			http.Error(w, "expected a POST to /info with outcomeMeta", http.StatusBadRequest)
			return
		}
		w.Write(fixture)
	}))
	defer server.Close()

	client, err := hip4.NewClient(hip4.Config{Network: network, BaseURL: server.URL, RateLimiter: limiter})
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	snapshot, err := client.OutcomeMeta(ctx)
	if err != nil {
		return err
	}
	outcome, found := snapshot.FindOutcome(id)
	if !found {
		return fmt.Errorf("outcome %d absent on %s", id, snapshot.Network)
	}
	key := hip4.OutcomeKey{Network: snapshot.Network, ID: outcome.ID}
	fmt.Fprintf(report, "%s:%d %s\n", key.Network, key.ID, outcome.Name)
	if !bytes.Equal(bytes.TrimSpace(fixture), snapshot.RawJSON()) {
		return errors.New("snapshot lost source JSON")
	}
	for _, side := range []hip4.SideIndex{hip4.Side0, hip4.Side1} {
		spec, ok := outcome.Side(side)
		if !ok {
			return fmt.Errorf("missing metadata for side %d", side)
		}
		encoding, err := hip4.EncodeOutcome(key.ID, side)
		if err != nil {
			return err
		}
		coin, coinErr := encoding.Coin()
		token, tokenErr := encoding.Token()
		asset, assetErr := encoding.Asset()
		if err := errors.Join(coinErr, tokenErr, assetErr); err != nil {
			return err
		}
		verify := func(id hip4.OutcomeID, index hip4.SideIndex, err error) error {
			if err != nil {
				return err
			}
			if id != key.ID || index != side {
				return errors.New("outcome identifier did not round-trip")
			}
			return nil
		}
		if err := errors.Join(verify(encoding.Decode()), verify(hip4.DecodeOutcomeCoin(coin)),
			verify(hip4.DecodeOutcomeToken(token)), verify(hip4.DecodeOutcomeAsset(asset))); err != nil {
			return err
		}
		fmt.Fprintf(report, "  side %d %q encoding=%d coin=%s token=%s asset=%d\n", side, spec.Name, encoding, coin, token, asset)
	}

	parsed := hip4.ParseDescription(outcome.Name, outcome.Description)
	fmt.Fprintf(report, "  template=%q format=%s raw=%q\n", parsed.TemplateID, parsed.Kind, parsed.Raw)
	if price, err := parsed.BinaryPrice(); err == nil {
		fmt.Fprintf(report, "  perp=%s threshold=%s time=%s\n", price.Perp, price.Threshold, price.TimeUTC.Format(time.RFC3339))
	} else if !errors.Is(err, hip4.ErrUnsupportedDescriptionTemplate) {
		return err
	} else {
		fmt.Fprintln(report, "  template semantics left uninterpreted")
	}
	links := snapshot.QuestionLinks(id)
	if len(links) == 0 {
		fmt.Fprintln(report, "  no question reference in this snapshot")
	}
	for _, link := range links {
		question, found := snapshot.FindQuestion(link.Question)
		if !found {
			fmt.Fprintf(report, "  unresolved question reference %d\n", link.Question)
			continue
		}
		description := hip4.ParseDescription(question.Name, question.Description)
		fmt.Fprintf(report, "  question %d role=%s template=%q fields=%d\n", question.ID, link.Role, description.TemplateID, len(description.Fields))
		historical, _ := question.SettledNamedOutcomes.Get()
		for _, historicalID := range historical {
			if _, found := snapshot.FindOutcome(historicalID); !found {
				fmt.Fprintf(report, "  historical reference %d has no definition in this snapshot\n", historicalID)
			}
		}
	}
	if requests.Load() != 1 {
		return fmt.Errorf("expected one HTTP request for %s, got %d", network, requests.Load())
	}
	return nil
}
