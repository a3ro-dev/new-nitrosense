// Package mcpserver exposes core.Service to AI agents over the Model Context Protocol (stdio).
// Read tools are always on; tools that change hardware only exist with allowWrite.
package mcpserver

import (
	"context"
	"fmt"

	"github.com/a3ro-dev/new-nitrosense/internal/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Run serves svc on stdin/stdout until the client disconnects.
func Run(svc core.Service, allowWrite bool) error {
	return New(svc, allowWrite).Run(context.Background(), &mcp.StdioTransport{})
}

type none struct{}

// add registers a tool whose handler returns any JSON-able value; errors become tool errors.
// Outputs are `any` so the SDK does not need to infer a schema for them.
func add[In any](s *mcp.Server, name, desc string, write bool, f func(In) (any, error)) {
	closed := false
	t := &mcp.Tool{Name: name, Description: desc, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: !write, OpenWorldHint: &closed}}
	if write {
		yes := true
		t.Annotations.DestructiveHint = &yes
	}
	mcp.AddTool(s, t, func(_ context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		out, err := f(in)
		return nil, out, err
	})
}

func done(msg string, args ...any) map[string]any {
	return map[string]any{"ok": true, "message": fmt.Sprintf(msg, args...)}
}

type fanIn struct {
	Mode   string `json:"mode" jsonschema:"auto, max, custom, curve or smart. curve and smart run a software controller for as long as this MCP server is alive; auto restores the EC's own curve"`
	CPUPct int    `json:"cpu_pct,omitempty" jsonschema:"fan percent 0-100, only for mode custom"`
	GPUPct *int   `json:"gpu_pct,omitempty" jsonschema:"GPU fan percent 0-100, only for mode custom; defaults to cpu_pct"`
}
type modeIn struct {
	Mode string `json:"mode" jsonschema:"one of the names list_operating_modes returns"`
}
type gpuModeIn struct {
	Mode string `json:"mode" jsonschema:"hybrid or discrete; applies after a reboot and only on models with a MUX"`
}
type wattsIn struct {
	Watts float64 `json:"watts" jsonschema:"power limit in watts, within the range gpu_status reports; needs an elevated server"`
}
type clocksIn struct {
	MinMHz int `json:"min_mhz" jsonschema:"lowest graphics clock in MHz"`
	MaxMHz int `json:"max_mhz" jsonschema:"highest graphics clock in MHz"`
}
type pidIn struct {
	PID int `json:"pid" jsonschema:"process id from gpu_status processes; the process is terminated"`
}

// New builds the server. It is separate from Run so tests can connect an in-memory client.
func New(svc core.Service, allowWrite bool) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "nitro", Version: "v0.1.0"}, &mcp.ServerOptions{
		Instructions: "Controls and inspects an Acer Nitro laptop. Start with status, gpu_status and diagnose. " +
			"Write tools exist only if the server was started with --allow-write.",
	})

	add(s, "status", "Live temperatures, fan RPM, fan mode (auto/max/custom/curve/smart), commanded fan percent, CPU/GPU/RAM usage and operating mode.",
		false, func(none) (any, error) { return svc.Snapshot() })
	add(s, "gpu_status", "dGPU state: power, clocks, VRAM, P-state, throttle reasons and processes using it. If the dGPU is asleep (awake=false) it is NOT queried, so it stays asleep.",
		false, func(none) (any, error) { return svc.GPU() })
	add(s, "device_info", "Model, serial, SNID, BIOS, CPU, GPU, RAM and OS of this laptop.",
		false, func(none) (any, error) { return svc.DeviceInfo() })
	add(s, "diagnose", "Health checks (fans, thermals, battery, storage, memory, GPU, drivers, Acer services), each ok/warn/fail/skip with a detail. Takes several seconds.",
		false, func(none) (any, error) {
			cs, err := svc.Diagnose()
			return map[string]any{"checks": cs}, err
		})
	add(s, "list_operating_modes", "Operating modes this model supports and the current one.",
		false, func(none) (any, error) {
			modes, err := svc.OperatingModes()
			if err != nil {
				return nil, err
			}
			cur := ""
			if snap, err := svc.Snapshot(); err == nil {
				cur = snap.OperatingMode
			}
			return map[string]any{"supported": modes, "current": cur}, nil
		})

	if !allowWrite {
		return s
	}
	add(s, "set_fan_mode", "Change fan control. Fans pinned low or off can overheat the laptop; prefer curve or smart over custom.",
		true, func(in fanIn) (any, error) {
			gpu := in.CPUPct
			if in.GPUPct != nil {
				gpu = *in.GPUPct
			}
			if err := svc.SetFanMode(in.Mode, in.CPUPct, gpu); err != nil {
				return nil, err
			}
			return done("fan mode %s", in.Mode), nil
		})
	add(s, "set_operating_mode", "Switch the laptop's operating mode (changes CPU/GPU power limits and fan behaviour).",
		true, func(in modeIn) (any, error) {
			if err := svc.SetOperatingMode(in.Mode); err != nil {
				return nil, err
			}
			return done("operating mode %s", in.Mode), nil
		})
	add(s, "set_gpu_power_limit", "Set the dGPU power limit with nvidia-smi -pl. Wakes the dGPU. Needs an elevated server.",
		true, func(in wattsIn) (any, error) {
			if err := svc.SetGPUPowerLimit(in.Watts); err != nil {
				return nil, err
			}
			return done("GPU power limit %.0f W", in.Watts), nil
		})
	add(s, "lock_gpu_clocks", "Lock the dGPU graphics clock range with nvidia-smi -lgc. Wakes the dGPU. Needs an elevated server.",
		true, func(in clocksIn) (any, error) {
			if err := svc.LockGPUClocks(in.MinMHz, in.MaxMHz); err != nil {
				return nil, err
			}
			return done("GPU clocks locked to %d-%d MHz", in.MinMHz, in.MaxMHz), nil
		})
	add(s, "reset_gpu_clocks", "Undo lock_gpu_clocks (nvidia-smi -rgc). Needs an elevated server.",
		true, func(none) (any, error) {
			if err := svc.ResetGPUClocks(); err != nil {
				return nil, err
			}
			return done("GPU clocks reset"), nil
		})
	add(s, "kill_gpu_process", "Terminate a process that is using the dGPU so the dGPU can sleep. Unsaved work in that process is lost; only pids gpu_status lists are accepted.",
		true, func(in pidIn) (any, error) {
			if err := svc.KillGPUProcess(in.PID); err != nil {
				return nil, err
			}
			return done("killed pid %d", in.PID), nil
		})
	add(s, "set_gpu_mode", "Switch hybrid/discrete GPU mode (MUX). Takes effect after a reboot; most Nitro models do not support it.",
		true, func(in gpuModeIn) (any, error) {
			if err := svc.SetGPUMode(in.Mode); err != nil {
				return nil, err
			}
			return done("GPU mode %s (reboot to apply)", in.Mode), nil
		})
	return s
}
