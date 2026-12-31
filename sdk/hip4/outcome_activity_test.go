package hip4

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestOutcomeActivityIdentityAndPrecision(t *testing.T) {
	var a OutcomeActivity
	now := time.Unix(42, 0)
	accept := func(channel, data string) error {
		return a.accept("#10", streamEnvelope{channel, json.RawMessage(data)}, now)
	}
	if err := accept("activeSpotAssetCtx", `{"coin":"#10","ctx":{"coin":"#10","dayNtlVlm":"9007199254740993.123456789","circulatingSupply":"8"}}`); err != nil || a.Volume != "9007199254740993.123456789" || a.VolumeAt != now {
		t.Fatal(a, err)
	}
	for _, bad := range []string{`{"coin":"#10","ctx":{"coin":"#11","dayNtlVlm":"4"}}`, `{"coin":"#10","ctx":{"coin":"#10","dayNtlVlm":"-1"}}`, `{"coin":"#10","ctx":{"coin":"#10","markPx":"1"}}`} {
		if accept("activeSpotAssetCtx", bad) == nil {
			t.Fatal(bad)
		}
	}
	row := `{"coin":"#10","px":"0.7","sz":"2","time":1000,"tid":7,"hash":"h","side":"A"}`
	later := `{"coin":"#10","px":"0.6","sz":"1","time":2000,"tid":8,"hash":"h","side":"B"}`
	if err := accept("trades", "["+row+","+later+"]"); err != nil || len(a.Trades) != 2 || a.Trades[0].Price != "0.6" {
		t.Fatal(a, err)
	}
	for _, bad := range []string{"null", "[" + row + "," + row + "]", `[{"coin":"#11","px":"0.7","sz":"1","time":1,"tid":1,"hash":"h","side":"B"}]`} {
		if accept("trades", bad) == nil {
			t.Fatal(bad)
		}
	}
	if accept("trades", "[]") != nil || len(a.Trades) != 0 || a.TradesAt.IsZero() {
		t.Fatal("empty batch")
	}
}

func TestActivityWhileBookSlotsOccupied(t *testing.T) {
	c, err := NewStreamClient(StreamConfig{Network: Mainnet})
	if err != nil {
		t.Fatal(err)
	}
	c.admission, err = newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for range 2 {
		release, e := c.admission.acquireConnection(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer release()
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, e := websocket.Accept(w, r, nil)
		if e != nil {
			t.Error(e)
			return
		}
		defer ws.CloseNow()
		for _, want := range []string{"activeAssetCtx", "trades"} {
			_, raw, e := ws.Read(ctx)
			if e != nil || !strings.Contains(string(raw), want) || !strings.Contains(string(raw), "#10") {
				t.Error(e, string(raw))
				return
			}
		}
		for _, msg := range []string{`{"channel":"trades","data":[]}`, `{"channel":"activeSpotAssetCtx","data":{"coin":"#10","ctx":{"coin":"#10","dayNtlVlm":"0"}}}`} {
			if e := ws.Write(ctx, websocket.MessageText, []byte(msg)); e != nil {
				t.Error(e)
				return
			}
		}
		ws.Read(ctx)
	}))
	defer server.Close()
	c.endpoint = "ws" + strings.TrimPrefix(server.URL, "http")
	a, err := c.OutcomeActivitySnapshot(ctx, 10)
	if err != nil || a.TradesAt.IsZero() || a.Volume != "0" {
		t.Fatal(a, err)
	}
	if c.admission.connections.InFlight() != 2 || c.admission.activitySlots.InFlight() != 0 || c.admission.subscriptions.InFlight() != 0 {
		t.Fatal("unexpected permits after snapshot")
	}
}
