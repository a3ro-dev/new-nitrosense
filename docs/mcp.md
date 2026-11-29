# MCP server

`nitro mcp` is a [Model Context Protocol](https://modelcontextprotocol.io) server on stdio, so AI agents can read
this laptop's sensors and, if you allow it, change fan and GPU settings. Built on the official Go SDK
(`github.com/modelcontextprotocol/go-sdk`).

```
nitro mcp                 read-only tools
nitro mcp --allow-write   also register the write tools
nitro --backend wmi mcp   use the direct WMI backend (needs an elevated process)
```

Nothing is printed to stdout except protocol messages.

## Tools

Always available (read-only):

| tool | returns |
|------|---------|
| `status` | temps, fan RPM, fan mode, commanded %, CPU/GPU/RAM usage, operating mode |
| `gpu_status` | dGPU power/clocks/VRAM/P-state, throttle reasons, processes. A sleeping dGPU is **not** queried (`awake: false`) |
| `device_info` | model, serial, SNID, BIOS, CPU, GPU, RAM, OS |
| `diagnose` | fans, thermals, battery, storage, memory, GPU, drivers, Acer services; each `ok`/`warn`/`fail`/`skip` |
| `list_operating_modes` | supported modes (`quiet`, `balanced`, `performance`, `eco` on the ANV15-51) and the current one |

Only with `--allow-write` (all annotated `destructiveHint: true`):

| tool | effect |
|------|--------|
| `set_fan_mode` | `auto`, `max`, `custom` (+`cpu_pct`, `gpu_pct`), `curve`, `smart` |
| `set_operating_mode` | one of `list_operating_modes` |
| `set_gpu_power_limit` | `nvidia-smi -pl` (admin) |
| `lock_gpu_clocks` / `reset_gpu_clocks` | `nvidia-smi -lgc` / `-rgc` (admin) |
| `kill_gpu_process` | terminates a pid that `gpu_status` lists (system processes refused) |
| `set_gpu_mode` | hybrid/discrete MUX; the ANV15-51 has none, so this returns an error there |

`curve` and `smart` are software controllers that live inside the MCP server process. They stop, and the fans go
back to EC auto, when the agent disconnects. The GPU write tools need the server itself to run elevated.

## Claude Code

```
claude mcp add nitro -- C:\path\to\nitro.exe mcp
claude mcp add nitro-rw -- C:\path\to\nitro.exe mcp --allow-write
```

## Other agents (Cursor, Claude Desktop, Codex, ...)

```json
{
  "mcpServers": {
    "nitro": {
      "command": "C:\path\to\nitro.exe",
      "args": ["mcp"]
    }
  }
}
```

Add `"--allow-write"` to `args` to let the agent change settings. Prefer approving write tool calls one by one in
your client rather than auto-allowing them.
