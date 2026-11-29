package mcpserver

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/a3ro-dev/new-nitrosense/internal/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// connect serves a core.Fake over an in-memory pipe and returns a client session.
func connect(t *testing.T, allowWrite bool) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := New(core.NewFake(), allowWrite).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func tools(t *testing.T, cs *mcp.ClientSession) map[string]*mcp.Tool {
	t.Helper()
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]*mcp.Tool{}
	for _, tl := range res.Tools {
		m[tl.Name] = tl
	}
	return m
}

func names(m map[string]*mcp.Tool) string {
	var n []string
	for k := range m {
		n = append(n, k)
	}
	sort.Strings(n)
	return strings.Join(n, ",")
}

func TestReadOnlyByDefault(t *testing.T) {
	m := tools(t, connect(t, false))
	if got, want := names(m), "device_info,diagnose,gpu_status,list_operating_modes,status"; got != want {
		t.Errorf("tools = %s, want %s", got, want)
	}
	for _, tl := range m {
		if !tl.Annotations.ReadOnlyHint {
			t.Errorf("%s should be marked read-only", tl.Name)
		}
	}
}

func TestWriteToolsOnlyWithFlagAndMarkedDestructive(t *testing.T) {
	m := tools(t, connect(t, true))
	for _, n := range []string{"set_fan_mode", "set_operating_mode", "set_gpu_power_limit", "lock_gpu_clocks", "reset_gpu_clocks", "kill_gpu_process", "set_gpu_mode"} {
		tl := m[n]
		if tl == nil {
			t.Errorf("missing write tool %s", n)
			continue
		}
		if tl.Annotations.ReadOnlyHint || tl.Annotations.DestructiveHint == nil || !*tl.Annotations.DestructiveHint {
			t.Errorf("%s must be destructive and not read-only: %+v", n, tl.Annotations)
		}
	}
}

func TestCallTools(t *testing.T) {
	cs := connect(t, true)
	ctx := context.Background()
	for _, c := range []struct {
		name string
		args map[string]any
	}{
		{"status", map[string]any{}}, {"gpu_status", map[string]any{}}, {"device_info", map[string]any{}},
		{"diagnose", map[string]any{}}, {"list_operating_modes", map[string]any{}},
		{"set_fan_mode", map[string]any{"mode": "custom", "cpu_pct": 40}},
		{"set_operating_mode", map[string]any{"mode": "quiet"}},
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: c.name, Arguments: c.args})
		if err != nil || res.IsError {
			t.Errorf("%s: err=%v result=%+v", c.name, err, res)
		}
	}
}
