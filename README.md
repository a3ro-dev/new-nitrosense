<img src="assets/icon.svg" width="96" height="96" alt="new-nitrosense logo">

# new-nitrosense

# **FUCK YOU ACER**

A small Go replacement for Acer NitroSense (166 MB Electron app) on Nitro laptops.
One static `.exe`, no runtime. Download it from [Releases](../../releases/latest), or see the [website](https://a3ro-dev.github.io/new-nitrosense/).

![Overview](docs/preview/shots/overview-1280x1150-dark.png)

| | |
|---|---|
| ![Fans](docs/preview/shots/fans-1280x800-dark.png) | ![Thermals](docs/preview/shots/thermals-1280x800-dark.png) |
| ![GPU](docs/preview/shots/gpu-1280x800-dark.png) | ![Power](docs/preview/shots/power-1280x800-dark.png) |

Light theme and more sizes are in [docs/preview/shots](docs/preview/shots). The shots come from a recorded trace, see [docs/preview](docs/preview/README.md).

```
nitro status                 temps, fan RPM, fan mode
nitro watch                  status every 2s
nitro fan auto|max           EC modes (auto stops fans at idle)
nitro fan custom CPU% [GPU%] fixed speed
nitro curve                  software curve with a 25% floor
nitro smart                  curve + load feed-forward + temperature-trend pre-ramp
nitro mode [NAME]            show/set operating mode (quiet, balanced, performance, eco)
nitro gpu | info | diagnose  dGPU status, device info, health checks
nitro mcp [--allow-write]    MCP server for AI agents, see docs/mcp.md
```

All of it is `internal/core`, one `Service` API shared by the CLI, tray, GUI and MCP server.

`nitro-tray.exe` is the same thing as a system-tray app (no window, ~3 MB): hover for live
temps and fan RPM, right-click for Auto / Max / Curve / Custom 30-50-70-100%. It starts in
Curve mode, and Quit hands the fans back to EC Auto. Only run one copy at a time.

By default it talks to Acer's own `AcerAgentService` (the same local TCP channel
NitroSense uses), so it needs no admin rights. `nitro --backend wmi status` (also `fan`,
`curve`) skips Acer's services and calls the EC's WMI interface directly; that needs an
elevated terminal and has not been run on real hardware yet.

CPU temperature: Windows only sees a frozen 25°C on this laptop. `scripts/install.ps1` installs the
signed [PawnIO](https://pawnio.eu) driver (pinned, hash-checked) and the app, running elevated, reads
the real package/per-core temperature and package watts from the CPU's MSRs (read only). Without it
`nitro status` shows CPU `n/a` and the fan curve follows the GPU/system sensors.

How it works and why Auto shows 0 RPM: [docs/reverse-engineering.md](docs/reverse-engineering.md).

**Needs:** Windows 10/11 with WebView2 (for the window), and, for the default backend, Acer's own `AcerAgentService`
(it ships with NitroSense and Acer's driver package, so a fresh Windows install on a new SSD needs one of those
first). The `wmi` backend removes that dependency in theory but has not been verified on hardware.

Tested on: Nitro ANV15-51.
