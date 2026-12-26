# DipDesk RF Toolbox — DD1 candidate (RAW PC Link)

Base: upstream DipDesk 0.6.0, commit e4848a6f56071508fbb89c9b754e8842548de6bb.
Independent community adaptation of myqrplife/DipDesk, GPL v3 or later. RF
Toolbox firmware is maintained at https://github.com/alvarezschanz-wq/NanoVNA-DipStick.
No firmware modifications are needed. This is a development candidate, not
an upstream or stable release.

## Scope and limits

- Only original NanoVNA-F v1 (F1), RF Toolbox v0.4.0-RC4, with the compatible
  PC Link identity ("NanoVNA-F", "DipStick-F V0.3-USB-alpha2", protocol 0.3.0).
  The reported protocol version is not the firmware's release version.
  F2, F3 and H4 RF Toolbox variants are not enabled by this profile.
- USB CDC ACM 0483:5740; existing serial transport, no echo, prompt `ch> `.
  Explicit RAW negotiation: `ping`, `cal off`, `cal`. No vbat, firmware write,
  remote calibrate, resume or restore-sweep command is sent for this profile.
- Nominal frequency range 50000–1300000000 Hz, 2–201 points per segment.
  Up to 6401 points using segmented acquisition; averaging preserves the grid.
  Masks 3 and 7 provide the nominal frequency and complex S11 or S11/S21. The
  instrument actually samples both channels sequentially even for mask 3.
- Exact reported nominal frequencies are retained in charts, marker lookup,
  sweep results, CSV and Touchstone exports. Integer nominal frequencies are
  not an independent guarantee of oscillator frequency accuracy. Invalid rows,
  wrong grid, non-finite values, errors and incomplete sweeps fail closed.
  S12/S22 are not measured; they remain marked as zero placeholders in S2P.
- Tune mode acquires a legal two-point segment and uses only the target sample.
  Cancellation stops at a segment boundary or after the current scan reply;
  no asynchronous cancellation command is available. Lost link requires a
  fresh connection. Physical middle button exits PC Link on the NanoVNA-F.
- DD1 is intentionally RAW only. The PC calibration wizard, Cable Check,
  Coax Test and Choke Check are deferred until DD2 verifies instrument-specific
  correction. Other devices keep their calibration workflow. RF Toolbox
  saved data lives in a separate rf-toolbox-f1 subdirectory, with simulated data
  under demo. Exports are marked RAW; RAW S11/S21 and derived filter/SWR curves
  are diagnostic only, not reliable calibrated RF measurements.
- New RF TOOLBOX DEMO uses a no-echo simulator with synthetic data; original
  TRY THE DEMO and V2 protocol remain intact. Simulation cannot certify RF
  accuracy, USB timing, hardware transitions, or Windows serial enumeration.

## Build and regression

Windows PowerShell, Go >= 1.22.1:

```powershell
go test -run RFToolbox -v .
go test .
go build -o DipDesk-RF-Toolbox-DD1.exe .
.\DipDesk-RF-Toolbox-DD1.exe -data "$env:LOCALAPPDATA\DipDesk-RFToolbox-DD1" -out "$env:USERPROFILE\Documents\DipDesk-RFToolbox-DD1"
```

Physical checklist (close NanoVNA Saver and any serial terminal first):

1. Original demo: charts, filter and calibration screen still work.
2. RF TOOLBOX DEMO: title identifies F1, status RAW · DD1, points supported.
3. F1 RC4: RF Toolbox > PC Link (USB), then attach data cable and connect COM.
   Confirm board/PC Link 0.3.0, RAW · DD1, segment capacity 201.
4. Charts: 7.000–7.300 MHz, 201 points; change to 401 and 801.
   Confirm complete sweeps and correct frequency endpoints. Test averaging.
5. Filter / S21: 4.431–4.433 MHz, 201 points, then 401. Use passive DUT only.
   Verify change between LOAD/THRU/attenuator/filter, compare complex RAW data
   to a separate RAW NanoVNA Saver session on equivalent grids.
6. Save RAW CSV/S2P. Check first/last Hz and sample counts, both channels,
   and no implied S12/S22 measurement. Do not compare uncorrected insertion
   loss to calibrated results.
7. Tune mode near 7.030 MHz; stop/restart, switch view during acquisition,
   disconnect in app, unplug, press physical middle button. Re-enter PC Link,
   reconnect, repeat scan. Test unplug during acquisition; no partial data
   should be presented as fresh valid sweep.
8. Report OS, COM port, firmware public version, settings, observed time,
   screenshots/errors and representative RAW exports. No physical validation
   is claimed until this checklist is completed. Stop on instability.

DD2: validate host calibration, S11/S21 phase and error handling, transitions
270/540/810 MHz, exact-grid interpolation and isolation/THRU using hardware.
Only then enable calibrated results for the F1 profile.

## Candidate build evidence (2026-12-26)

Go 1.24.11 linux/amd64 (toolchain download SHA-256 verified against the official
release metadata). Baseline upstream package tests passed before changes.
Candidate checks: seven RF Toolbox tests passed, 38 total test events passed
(no skipped or failed events), go vet passed, all three changed JavaScript
files pass node --check. Windows amd64 cross-build (CGO_ENABLED=0) succeeded
and was identified as PE32+ x86-64 GUI executable. Windows runtime and actual
RF/USB hardware remain unverified.

## Physical acceptance (2026-12-26)

LU1WBA confirmed successful physical tests of DD1 and pushed commit f322c0a
to the fork’s rf-toolbox-compat branch. The reported F1 screenshot shows
PC Link 0.3.0 on COM10, 401 points over 4.431–4.433 MHz, a CW band-pass
response and a reported 412 Hz bandwidth. Those readings were RAW and do not
constitute an RF accuracy certification. DD2 is the next candidate, with its
own validation checklist in RF-Toolbox-DD2.md.
