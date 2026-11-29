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

Also: the service's `CPU_TEMPERATURE` is stuck at 25°C on this model, so
anything driven by it is wrong. The curve uses the hottest sensor.

## WMI (AcerGamingFunction), for dropping Acer's services

Methods take/return packed `uint64`/`uint32` (`gmInput`/`gmOutput`):
`GetGamingSysInfo`, `Set/GetGamingFanBehavior`, `Set/GetGamingFanSpeed`,
`Set/GetGamingFanTable`, `Set/GetGamingProfile`, `Set/GetGamingMiscSetting`,
`Set/GetGamingKBBacklight`, `Set/GetGamingRgbKb`, `Set/GetCPUOverclockingProfile`.
Bit layouts: TODO, being pulled from `AcerHardwareService.exe`.
