# NitroSense, reverse engineered

Target: Acer Nitro ANV15-51, NitroSense 5.0.1473 (`ULICTekInc.NitroSenseforNotebook`, MSIX).

## Stack

```
NitroSense.exe  (Electron + Angular, 166 MB exe, ULIC Tek)
   │  TCP 127.0.0.1:46933   "ACER" + u32le packetId + JSON
   ▼
AcerAgentService.exe   (native C++, LocalSystem, DriverStore\predatorservice.inf_*)
   │  named pipe  (namedpipe_hardware_service_function::WMI*)
   ▼
AcerHardwareService.exe (native C++)
   │  WMI  root\WMI : AcerGamingFunction   (admin only)
   ▼
Embedded controller (fans, temps, RGB, modes)
```

The Electron UI does no hardware work. It also ships an embedded MQTT broker
(aedes), an HTTPS/Express server, FCM push, a store updater and a simulator.

## TCP protocol (AcerAgentService, port 46933)

Request: `"ACER"` + `uint32 little-endian packetId` + JSON body. No length prefix.
Reply: one pretty-printed JSON object `{ "data": ..., "request": "...", "result": "0" }`.
`result != "0"` is an error.

Optional AES-256-ECB if `HKLM\SOFTWARE\OEM\AcerAgentService\SupportAES` is non-zero
(key in `AESkey` beside it). Off on this machine.

| id  | name                 | body                                         |
|-----|----------------------|----------------------------------------------|
| 0   | INITIALIZATION       | `{"Function":"VERSION"}` → `"1.2.2108.1"`     |
| 10  | GET_MONITOR_DATA     | `{}` → temps, RPM, clocks, usage             |
| 20  | GET_UPDATED_DATA     | `{"Function":"FAN_CONTROL"}` etc.            |
| 30  | GET_CONNECTED_DEVICE | `{}`                                         |
| 40  | GET_LIGHTING_EFFECT_CAPABILITY |                                    |
| 100 | SET_DEVICE_DATA      | `{"Function":"FAN_CONTROL","Parameter":{...}}` |

`FAN_CONTROL` parameter: `{"mode":0|1|2, "custom_fan_data":[{"fan_custom_auto":0,"fan_custom_speed":<pct>,"fan_index":0,"fan_name":"CPU"},{... "GPU"}]}`
with mode `0=Auto, 1=Max, 2=Custom`.

Other `Function` keys seen: `OPERATING_MODE, OVERCLOCKING_MODE, AC_STATUS,
TURBO_BUTTON_STATUS, SOUND_MODE, STICKY_KEY, WIN_KEY, BACKLIGHT_30S,
LCD_OVERDRIVE, BOOT_SOUND, GPU_MODE, BATTERY_BOOST, LIGHTING`.

## Why Auto shows 0 RPM

It is not a UI bug. The UI prints `CPU_FANSPEED`/`GPU1_FANSPEED` as-is, and the
service reports real tachometer readings. Measured on 2026-11-29:

```
mode custom 50%   CPU 4122 rpm  GPU 3949 rpm   GPU 34°C
-> set mode auto
+0s               CPU 1267 rpm  GPU  798 rpm
+5s .. +60s       CPU    0 rpm  GPU    0 rpm   GPU 34 -> 41°C, still climbing
```

The EC's built-in Auto curve has a fan-stop zone: below its threshold it turns
the fans fully off and lets the chassis heat-soak until the curve kicks in.
NitroSense offers no way to change that curve. `nitro curve` replaces Auto
with a software curve that never drops below 25%.

Also: every Windows-visible CPU temperature on this model is a frozen 25°C: the service's
`CPU_TEMPERATURE`, the EC via WMI sensor 0x01, and the ACPI thermal zone (298 K). The real value
only exists in the CPU's own MSRs, which `internal/cpusensor` reads through the signed
[PawnIO](https://pawnio.eu) driver (the app runs elevated). Package temp is `TjMax - bits 22:16` of
`IA32_PACKAGE_THERM_STATUS` (0x1B1), per core from `IA32_THERM_STATUS` (0x19C) with the thread pinned
to each core, TjMax from `MSR_TEMPERATURE_TARGET` (0x1A2), package power from the RAPL energy counter
(0x611, unit from 0x606). Without PawnIO, `CPUTempValid` is false and the fan controller ignores the
EC's CPU value and follows GPU/system temperatures.

## WMI encodings (AcerGamingFunction)

Everything below was read from the disassembly of the DriverStore binaries
(`predatorservice.inf_amd64_c634eb8e856fb962`, NitroSense 5.0.1473 era), analysed with
capstone + pefile, no debugger and no calls to the EC. Addresses are image VAs (base `0x140000000`).

- `AcerHardwareService.exe` sha256 `b8b7d609...74b0b4`: the WMI end of the pipe.
- `AcerAgentService.exe` sha256 `46533208...959484`: the pipe client that actually builds `gmInput`.

**The key finding:** `AcerHardwareService.exe` builds none of the fan/sensor bit layouts. Its pipe
handlers (`wmi_set_gaming_fan_group_behavior` 0x14000cfa0, `..._fan_group_speed` 0x14000d2c0,
`..._get_gaming_system_information` 0x14000b3f0, ...) read a raw `u64`/`u32` from the pipe message,
log it (`"WMI SetGamingFanGroupBehaviorFunction input: 0x%I64X"`) and pass it straight to a WMI wrapper.
The layouts live in `AcerAgentService.exe`, which is where they were traced.

### Transport (proven)

Every wrapper does: `ROOT\WMI` -> `SELECT * FROM AcerGamingFunction` -> first instance -> `ExecMethod`
with one in-param `gmInput` and one out-param `gmOutput`. Types, from the VARIANT tags the wrappers build
(0x13 = VT_UI4, 0x15 = VT_UI8):

| method | wrapper | gmInput | gmOutput |
|--------|---------|---------|----------|
| GetGamingSysInfo | 0x140021910 | uint32 | uint64 |
| SetGamingFanBehavior | 0x140021ad0 | uint64 | uint32 |
| GetGamingFanBehavior | 0x140021c90 | uint32 | uint64 |
| SetGamingFanSpeed | 0x140021e50 | uint64 | uint32 |
| GetGamingFanSpeed | 0x140022010 | uint32 | uint64 |
| SetGamingFanTable | 0x1400221d0 | uint64 | uint32 |
| GetGamingFanTable | 0x14000d770 (inline) | uint32 | uint64 |
| Set/GetGamingMiscSetting | 0x140022390 / 0x140022550 | u64 / u32 | u32 / u64 |
| Set/GetGamingProfile | 0x140021330 / 0x1400214f0 | u64 / u32 | u32 / u64 |

Not elevated, `Get-CimInstance root\WMI AcerGamingFunction` fails with "Access denied" (checked on this machine).

### GetGamingSysInfo: sensors

`AcerAgentService.exe` reads sensors in small thunks dispatched from the monitor builder at 0x1400252d0
(the one that emits `CPU_TEMPERATURE`, `CPU_FANSPEED`, ...). Each thunk calls the pipe client 0x140018500
with a constant. The result slot of each thunk is the stack slot later written to its JSON key, which is how
sensor ids were mapped to names.

```
input  = 0x01 | sensor << 8        (thunk 0x14003cb90: mov ecx, 0x101 -> CPU_TEMPERATURE)
output : bits 0-7   status, 0 = ok (every caller does test al,al / jne fail)
         bits 8-23  reading, shr 8 + movzx ax   (degrees C or RPM, stored as plain integers)
```

| sensor | thunk | JSON key (stack slot) | meaning |
|--------|-------|-----------------------|---------|
| 0x01 | 0x14003cb90 | CPU_TEMPERATURE (+0x1e8) | CPU temp |
| 0x02 | 0x14003cbf0 | CPU_FANSPEED (+0x1e4) | CPU fan RPM |
| 0x03 | 0x14003cbc0 | SYS1_TEMPERATURE (+0x1e0) | system temp |
| 0x02 | 0x14003cc20 | SYS1_FANSPEED (+0x1dc) | reuses the CPU fan sensor |
| 0x06 | 0x14003cc80 idx 0 | GPU1_FANSPEED (+0x1d8) | GPU fan RPM (table `{6, 9}`) |
| 0x09 | 0x14003cc80 idx 1 | GPU2_FANSPEED (+0x1d4) | second GPU fan (table entry; idx 1 caller not traced) |
| 0x0A | 0x14003cd10 idx 0 | GPU1_TEMPERATURE (+0x1f0) | GPU temp (table `{0xA, 0xB}`) |
| 0x0B | 0x14003cd10 idx 1 | (GPU2 temp) | second GPU |
| 0x08 | 0x14003cc50 | slot +0x260 | SYS2 fan, name inferred |

Correction to the Linux `acer-wmi` cross-check: the low byte (command) is `0x01` for a sensor read, not `0x02`.
The rest (sensor ids 1/2/6/0x0A, value `(out >> 8) & 0xFFFF`) matches Linux.

Other command bytes seen: input `0x00` (0x14003c9b0, 0x140013700) returns a capability bitmask at
`(out >> 24) & 0xFFFF` (0x14003b0e0 turns it into fan counts: bit 1 CPU fan, bits 5 and 8 GPU fans,
bits 3 and 7 system fans; bit n-1 lines up with sensor id n). Input `0x02` (0x14003c800, 0x140016340)
reads battery boost: `(out & 0xFF) == 0 && (out >> 40) & 0xFF == 1`.

### SetGamingFanBehavior / GetGamingFanBehavior

Auto and max are built at 0x14002b92a..0x14002b9c1 (JSON `FAN_CONTROL` mode != 2); custom at 0x14003d2f6..0x14003d3ef
(`fan_custom_auto` per fan decides auto vs custom). The same loop shape in both:

```
select (bits 0-15):  CPU = 0x1, GPU1 = 0x8, GPU2 = 0x10      (1 << (3+i) for GPU i)
mode   (bits 16+):   2-bit field per fan: CPU at <<16, GPU i at <<(22 + 2i)
                     1 = auto, 2 = max, 3 = custom
SetGamingFanBehavior input = modes << 16 | select
```

(`shl rbx, 0x10; or rbx, rdi` at 0x14002b9b7 / 0x14003d382 / 0x14003d3e5.) JSON mode 0 / 1 becomes EC mode `mode + 1`
(`lea rbx,[r12+1]` at 0x14002b975). For custom, auto-flagged and custom-flagged fans are sent as two separate calls.
Output (u32): low byte 0 = ok (`test al,al; je` at 0x14003d393).

Examples for CPU + GPU1: auto `0x410009`, max `0x820009`, custom `0xC30009`.

Read side (0x14003b590): input is just the select mask (CPU 0x1, then `bts rcx, 3+i` per GPU), output u64:

```
CPU   mode = (out >> 8) & 3           (and eax,0x300 / cmp 0x300 -> custom, 0x100 -> auto)
GPU i mode = (out >> (14 + 2i)) & 3   (lea ecx,[rsi*2+0xe]; shr rax,cl; and eax,3 at 0x14003bcd9)
low byte   = status
```

### SetGamingFanSpeed / GetGamingFanSpeed

```
Set input = fan | percent << 8   CPU fan = 1 (0x14003d44b: shl rcx,8; or rcx,1), GPU i = 4 + i (lea eax,[rbx+4], 0x14003d4c6)
Get input = fan                  CPU = 1 (0x14003b8fa), GPU i = 4 + i (lea ecx,[rsi+4], 0x14003beb4)
Get output: byte 0 status (test bl,bl), percent = (out >> 8) & 0xFF   (shr rbx,8; movzx eax,bl at 0x14003b920)
Set output (u32): low byte 0 = ok
```

Acer sends behavior first, then the speed for each fan whose mode is custom (0x14003d43f onward).

### Fan table

`Set/GetGamingFanTable` exist as pipe commands and WMI wrappers (0x1400221d0, 0x14000d770) with the types in the
table above, but nothing in `AcerAgentService.exe` or `AcerCentralService.exe` ever sends those pipe commands, and
the handlers pass the value through untouched. NitroSense never uses the fan table, so the format cannot be proven
from Acer's binaries. Not implemented.

### Confidence

| item | confidence | basis |
|------|-----------|-------|
| WMI path, class, `gmInput`/`gmOutput`, VT types of each method | high | wrapper disassembly |
| GetGamingSysInfo input `0x01 \| sensor<<8`, status byte, value `(out>>8)&0xFFFF` | high | 7 thunks, constants and shifts read directly |
| sensor 1 CPU temp, 2 CPU fan, 3 sys temp, 6 GPU fan, 0x0A GPU temp | high | slot -> JSON key mapping; matches Linux |
| sensors 9 / 0x0B (GPU2), 8 (SYS2) | medium | table entries and fan-count bits, second-index caller not traced |
| capability (input 0) and battery boost (input 2) layouts | medium | consumers traced, names inferred |
| SetGamingFanBehavior select bits and 2-bit modes at 16 / 22, modes 1/2/3 | high | three build sites, matches Linux |
| GetGamingFanBehavior output fields at bits 8 and 14 | high | decode sites 0x14003b791, 0x14003bcd9; GPU2 at bit 16 follows the loop |
| SetGamingFanSpeed `fan \| pct<<8`, CPU 1, GPU 4 | high | 0x14003d44b, 0x14003d4c6 |
| GetGamingFanSpeed input = fan id, percent at bits 8-15 | high | 0x14003b8fd, 0x14003b920 |
| Set* output low byte 0 = success | medium | caller treats a zero low byte as ok; error code meanings unknown |
| SetGamingFanSpeed range 0-100 | low | Acer passes the JSON value unclamped; the EC's real limits are untested |
| Fan table | none | never used by Acer |

Nothing here was run against the EC: no `Set*` call was made on the target machine while writing this, and
`Get*` could not be exercised either because the shell was not elevated. The first run of `nitro --backend wmi status`
from an Administrator terminal is the first live check of the read layouts.

## Operating modes and GPU mode (ades)

Source: the NitroSense Electron bundle (`dist/main/main.js`, `dist/widgets/main/main.*.js`), then confirmed with
read-only calls on the ANV15-51 (no `SET_DEVICE_DATA` was sent).

`OPERATING_MODE` enum in the bundle:

| value | name | NitroSense label |
|-------|------|------------------|
| 0 | QUIET | Quiet |
| 1 | DEFAULT | Balanced |
| 4 | EXTREME | Performance |
| 5 | TURBO | Turbo (the hardware button on models that have it) |
| 6 | ECO | Battery saver, offered only on battery power (`batteryPowerNumList = [ECO, DEFAULT]`) |

Which of these a model accepts comes from `SUPPORT_OPERATING_MODE_CAPABILITY` (packet 0). The ANV15-51 answers
`[0, 1, 4, 6]`, so no Turbo. (`SUPPORT_OPERATING_MODE` returns the same as names: `QUIET, DEFAULT, EXTREME, ECO`.)

```
read   packet 20  {"Function":"OPERATING_MODE"}                              -> {"data":{"mode":4}}   (Extreme right now)
write  packet 100 {"Function":"OPERATING_MODE","Parameter":{"mode":N}}       (from setDeviceData/__packReq in the bundle; not sent here)
```

`core.OperatingModes()` maps the supported values to `quiet, balanced, performance, (turbo), eco`.
Windows power plans were not needed as a fallback: the service exposes the modes natively.

GPU mode (the MUX / "Discrete GPU only" switch): `GPU_MODE` takes `{"mode":0}` for hybrid and non-zero for
discrete-only (the UI's `DiscreteGPUonlyEnabled` is `gpuMode != 0`) and asks for a reboot. The ANV15-51 does
**not** support it: `SUPPORT_GPU_MODE` and `SUPPORT_GPU_MODE_CAPABILITY` both return `[0]`, and `GET_UPDATED_DATA
GPU_MODE` fails with `result: "1"`. `core.SetGPUMode` returns an error saying so; `GPUStatus.GPUMode` is `hybrid`
(Optimus with no MUX).

Other read-only probes on this machine: `ADAPTOR_STATUS` -> `{"status":1}` (AC plugged), `BATTERY_BOOST` -> `{"status":1}`,
`AC_STATUS`, `OVERCLOCKING_MODE` and `TURBO_BUTTON_STATUS` -> `result: "3"` (unsupported here).

## dGPU power state without waking it

`nvidia-smi` wakes an Optimus dGPU from D3. Before every query `core.GPU()` reads the PnP device's
`DEVPKEY_Device_PowerData` ({a45c254e-df1c-4efd-8020-67d146a850e0}, 32) through `CM_Get_DevNode_PropertyW`. It is a
`CM_POWER_DATA`: `u32 size`, then `u32 PD_MostRecentPowerState` (`PowerDeviceD0 = 1` ... `PowerDeviceD3 = 4`). In D3 the
status is built from PnP alone (`awake: false`, name from the devnode, driver cached) and `nvidia-smi` is never started.
Checked on this machine: the dGPU reads D0 while Ollama has it busy.

`nvidia-smi` facts for this GPU/driver (616.56): `power.limit` is `[N/A]` (use `enforced.power.limit`, 75 W; range 5-75 W),
WDDM hides per-process VRAM (`[N/A]`), `--query-compute-apps` lists only compute clients, and `nvidia-smi pmon -c 1`
also lists graphics (G) ones. Throttle reasons come from the `clocks_throttle_reasons.active` bitmask (same bits as
`-q -d PERFORMANCE`: 0x1 idle, 0x2 app clocks, 0x4 SW power cap, 0x8 HW slowdown, 0x20 SW thermal, 0x40 HW thermal, 0x80 power brake).

## Device identity

Serial is `Win32_BIOS.SerialNumber` (22 characters). No SNID value exists in `HKLM\SOFTWARE\OEM\*`,
`HKLM\SOFTWARE\Acer\*` or `Win32_SystemEnclosure` on this machine, so `DeviceInfo.SNID` is derived: characters 11-21 of the
22-character serial (how Acer documents the SNID). Treat it as derived, not read from the firmware.

Battery design capacity is not in `BatteryStaticData` here (WMI "Generic failure"); `powercfg /batteryreport /xml`
has `DesignCapacity`, `FullChargeCapacity` and `CycleCount`.
