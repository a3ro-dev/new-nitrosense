# cpusensor

Real CPU temperature and package power from Intel MSRs via the [PawnIO](https://pawnio.eu) driver.
Read only. Talks to the driver's device directly (`\.\GLOBALROOT\Device\PawnIO`, the same IOCTLs
LibreHardwareMonitor uses), so `PawnIOLib.dll` is not needed.

`IntelMSR.bin` is `IntelMSR.bin` from PawnIO.Modules release **0.2.12**, unmodified (release zip
SHA-256 `09698897ce19b92f1043a2e322cfcf0b1fe823e0b576971b178a65244fb0af9d`, file SHA-256
`30a5a302283de1e080dfee99e686eca91d7e53e911095cb91a320fb961f1ce12`). It is LGPL-2.1-or-later
(`COPYING.PawnIO.Modules`); source is https://github.com/namazso/PawnIO.Modules (`IntelMSR.p`). It is
embedded as a separate, replaceable blob that is loaded into the driver, not linked into the Go code.
To update: download the new release zip, replace the file, update the hashes above.
