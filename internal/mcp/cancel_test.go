package mcp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nlink-jp/mcp/client"

	"github.com/nlink-jp/abuse-lookup/internal/abuseipdb"
)

// waitingClient stands in for a lookup still in flight: it returns only when
// its ctx is cancelled (or after a while), and says which.
type waitingClient struct{ cancelled chan bool }

func (w waitingClient) wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		w.cancelled <- true
		return ctx.Err()
	case <-time.After(3 * time.Second):
		w.cancelled <- false
		return errors.New("not cancelled")
	}
}

func (w waitingClient) Check(ctx context.Context, _ string, _ int, _ bool) (*abuseipdb.CheckResult, *abuseipdb.RateLimit, error) {
	return nil, nil, w.wait(ctx)
}

func (w waitingClient) Reports(ctx context.Context, _ string, _, _, _ int) (*abuseipdb.ReportsPage, *abuseipdb.RateLimit, error) {
	return nil, nil, w.wait(ctx)
}

// A lookup cancelled midway (notifications/cancelled) stops its request to
// AbuseIPDB: the call's ctx reaches the client. Detaching the lookup from it
// would let the request run on, and fails here.
func TestACancelledLookupStopsItsRequest(t *testing.T) {
	for _, tc := range [][2]string{{"check_ip", `{"ip":"1.2.3.4"}`}, {"get_reports", `{"ip":"1.2.3.4"}`}} {
		wc := waitingClient{cancelled: make(chan bool, 1)}
		cl := openWith(t, newEngineWith(t, wc), client.Options{CancelNotice: true})
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		if _, err := cl.CallTool(ctx, tc[0], rawArgs(tc[1]), nil); err == nil {
			t.Errorf("the cancelled %s returned a result", tc[0])
		}
		cancel()
		select {
		case got := <-wc.cancelled:
			if !got {
				t.Errorf("%s: the request did not see the cancellation", tc[0])
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: the request never returned", tc[0])
		}
	}
}
