<img src="assets/icon.svg" width="64" height="64" alt="">

# new-nitrosense

A small Go replacement for Acer NitroSense (166 MB Electron app) on Nitro laptops.
One static `.exe`, no runtime. Built on CI, see Releases / Actions artifacts.

```
nitro status                 temps, fan RPM, fan mode
nitro watch                  status every 2s
nitro fan auto|max           EC modes (auto stops fans at idle)
nitro fan custom CPU% [GPU%] fixed speed
nitro curve                  software curve with a 25% floor
```

Right now it talks to Acer's own `AcerAgentService` (the same local TCP channel
NitroSense uses), so it needs no admin rights. A direct-WMI backend that drops
Acer's services entirely is in progress.

How it works and why Auto shows 0 RPM: [docs/reverse-engineering.md](docs/reverse-engineering.md).

Tested on: Nitro ANV15-51.
