package main

import (
	"context"
	"encoding/json"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestActivityView(t *testing.T) {
	a := hip4.OutcomeActivity{TradesAt: time.Now(), Trades: []hip4.OutcomeTrade{{ID: 9007199254740993, Time: 123, Price: "0.125", Quantity: "2", Hash: "secret"}}}
	data := activityView(10, a)
	rows := data["trades"].([]map[string]string)
	if data["dayNotional"] != nil || len(rows[0]) != 5 || rows[0]["id"] != "9007199254740993" || rows[0]["price"] != "0.125" {
		t.Fatal(data)
	}
	if cacheTTL("/api/markets/1/activity/0") != time.Minute {
		t.Fatal("uncached activity")
	}
}
func TestActivityLive(t *testing.T) {
	if os.Getenv("HIP4_ACTIVITY_LIVE") != "1" {
		t.Skip("opt-in public read")
	}
	for _, n := range []hip4.Network{hip4.Mainnet, hip4.Testnet} {
		c, e := hip4.NewClient(hip4.Config{Network: n})
		if e != nil {
			t.Fatal(e)
		}
		defer c.CloseIdleConnections()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		meta, e := c.OutcomeMeta(ctx)
		if e != nil {
			t.Fatal(e)
		}
		found := false
		for _, m := range catalogue(meta) {
			if m.Name != "Recurring" {
				continue
			}
			r := httptest.NewRequest("GET", "/api/markets/"+m.ID+"/activity/0?network="+string(n), nil).WithContext(ctx)
			w := httptest.NewRecorder()
			api{clients: map[hip4.Network]*hip4.Client{n: c}, activityEnabled: true}.serve(w, r)
			var result struct {
				Data struct {
					Coin, DayNotional, VolumeAt, TradesAt string
					Trades                                []map[string]string
				}
			}
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Data.Coin != "#"+m.ID+"0" || result.Data.TradesAt == "" || result.Data.VolumeAt == "" {
				t.Fatal(w.Body.String())
			}
			t.Log(n, result.Data.Coin, result.Data.VolumeAt, result.Data.DayNotional, len(result.Data.Trades))
			found = true
			break
		}
		if !found {
			t.Fatal("no recurring market")
		}
	}
}

func TestReportedDeadline(t *testing.T) {
	q := questionRef{Name: "template:sportsContestResult", Description: "resolutionDeadline:20270630-2359"}
	if reportedDeadline(market{Questions: []questionRef{q}}) != "20270630-2359" {
		t.Fatal("missing parent deadline")
	}
	for _, raw := range []string{"resolutionDeadline:20270230-1200", "time:20270630-2359", q.Description + "|" + q.Description, "resolutionDeadline:20270630-2358"} {
		if reportedDeadline(market{Name: "template:sportsContestWinner", Description: raw, Questions: []questionRef{q}}) != "" {
			t.Fatal(raw)
		}
	}
}
func TestActivityTieOutsideDisplayedRows(t *testing.T) {
	a := hip4.OutcomeActivity{TradesAt: time.Now()}
	for range 12 {
		a.Trades = append(a.Trades, hip4.OutcomeTrade{Time: 123, Price: "0.5"})
	}
	a.Trades = append(a.Trades, hip4.OutcomeTrade{Time: 123, Price: "0.51"})
	if activityView(10, a)["multipleLatestPrices"] != true {
		t.Fatal("ambiguous execution price")
	}
}
