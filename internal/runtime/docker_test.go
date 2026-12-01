package runtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/client"
)

// TestContainerWait_Condition guards against waiting with "not-running":
// ContainerRun registers the wait before starting the container, and a created
// container already counts as not running, so the daemon would answer at once
// with exit code 0 and the real exit code would be lost.
func TestContainerWait_Condition(t *testing.T) {
	cases := []struct {
		name    string
		removed bool
		want    string
	}{
		{"next exit", false, "next-exit"},
		{"removed (auto-remove container)", true, "removed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotCondition string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotCondition = r.URL.Query().Get("condition")
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"StatusCode":3}`))
			}))
			defer srv.Close()

			cli, err := client.NewClientWithOpts(
				client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")),
				client.WithVersion("1.41"),
			)
			if err != nil {
				t.Fatalf("client: %v", err)
			}
			rt := &DockerRuntime{cli: cli}

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			exitCh, errCh := rt.ContainerWait(ctx, "abc", ContainerWaitOptions{Removed: tc.removed})
			select {
			case code := <-exitCh:
				if code != 3 {
					t.Errorf("exit code = %d, want 3", code)
				}
			case err := <-errCh:
				t.Fatalf("wait error: %v", err)
			case <-ctx.Done():
				t.Fatal("timed out waiting for exit code")
			}

			if gotPath != "/v1.41/containers/abc/wait" {
				t.Errorf("path = %q", gotPath)
			}
			if gotCondition != tc.want {
				t.Errorf("condition = %q, want %q", gotCondition, tc.want)
			}
		})
	}
}
