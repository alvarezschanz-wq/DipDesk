# DipDesk RF Toolbox — RC1

Version 0.6.0-rc1 (application version 0.6.0-rftoolbox-rc1).
Fork: https://github.com/alvarezschanz-wq/DipDesk
Upstream: https://github.com/myqrplife/DipDesk (v0.6.0).
GNU GPL v3 or later; see LICENSE. Credit to upstream DipDesk, DipStick
(Dude Tested and Friends), NanoVNA-D (DiSlord), and LU1WBA.

## Scope and status

NanoVNA-F1 (50 kHz–1300 MHz), DipStick RF Toolbox RC4/RC5, PC Link 0.3.0,
USB serial. RC5 is recommended: it addresses the reported loss of
standalone S21 after exiting PC Link on RC4. Other RF Toolbox hardware
(F2, F3, H4) and wireless PC Link are not validated by this candidate.
The original DipDesk device protocols and demo remain available.
DD1–DD3 accepted on real F1 by LU1WBA (2026-12-26); see
[DD1](RF-Toolbox-DD1.md), [DD2](RF-Toolbox-DD2.md), [DD3](RF-Toolbox-DD3.md).
RC1 includes DD4 communication hardening and DD5 release preparation.
LU1WBA reported successful RC1 regression and stored PC calibration
reuse on 2026-12-26; firmware RC5 validation was confirmed on
2026-12-27. This is functional acceptance, not a certification of RF
accuracy. Specific VHF choke fixture compensation is not validated.
The Windows release binaries and original source package were built from
commit 65650657d0e81cc89ae34648631f921ec6d3a526 (DD5). The final
tag adds documentation only; no application or installer code changed.

## Install and connect (Windows 10/11 x64)

1. Close previous DipDesk and NanoVNA Saver. Check SHA256SUMS.txt
   against the release files (PowerShell: Get-FileHash -Algorithm SHA256).
   This candidate is unsigned; a matching hash checks the file, not the
   publisher's identity.
2. Run the Setup EXE (current user, no administrator needed) or extract
   the entire Windows ZIP into a folder and run DipDesk-RF-Toolbox.exe.
   Edge WebView2 is used where available; otherwise the default browser.
3. Switch on F1, enter RF Toolbox > PC Link (USB), connect a USB data
   cable and select the serial COM port. Confirm PC Link 0.3.0.
4. In demo, select RF TOOLBOX DEMO rather than TRY THE DEMO for F1 tests.
   Demo data is isolated from physical measurements.
5. Live status RAW · RC1 means uncorrected diagnostic S11/S21. CAL · RC1
   means the displayed data is covered by active PC calibration. PC CAL
   ONLY indicates a tool needs a suitable active calibration; there is
   no uncorrected fallback for calibrated-only tools.

Settings/data defaults are unchanged from DD3: %APPDATA%\DipDesk
(F1 calibration and saved result profile under rf-toolbox-f1), exports
under Documents\DipDesk. If earlier versions were launched with -data
or -out, launch RC1 with the same options. Back up the data folder via
Settings before upgrading. Close the original app before running this
fork; they share a data root by default. The dedicated installation path
is %LOCALAPPDATA%\Programs\DipDesk RF Toolbox. Uninstall removes only
this fork's program files/shortcuts, never the measurement data.

## Calibration and measurements

Host calibration uses OPEN, SHORT and 50-ohm LOAD on PORT 1 (SOL).
Include PORT 2 for ISOLATION and THRU (forward S21). Keep the physical
reference planes unchanged. Stored calibrations are inactive after any
reconnect; explicitly activate only after verifying instrument and
fixture, because PC Link lacks a reliable unique serial number.

| Tool | Preset | Points | Include PORT 2 |
|---|---|---:|---|
| Antenna / Cable / Coax | HF all bands (1.5–31 MHz) | 401 | for S21 |
| Cable refinement / Choke VHF | VHF / UHF (45–475 MHz) | 801 | for choke |
| Cable loss | LoRa / 33cm (800–1000 MHz) | 401 | no |
| Cable loss | 23cm (1240–1300 MHz) | 401 | no |
| Choke Check HF | HF all bands | 401 | yes |
| Filter / S21 | custom DUT span | 201 or more | yes |
| TDR / Distance | TDR (1.5–200 MHz) | 801 | no |

F1 supports up to 201 samples per native segment; bigger sweeps are
segmented by DipDesk. Actual nominal integer-Hz frequencies are retained.
SOL/S21 correction avoids interpolation across harmonic boundaries.
S12/S22 are not measured; their S2P placeholders are explicitly labelled.
Coax OPEN and SHORT must be at the same plane (do not add a long adapter
only for SHORT). Select the correct cable VF. TDR is bandpass reflection
impulse magnitude (Hann window), not step TDR or absolute impedance.
Choke: calibrate both ports; use READ LEADS according to the fixture
instructions, particularly at 6m/2m. A "leads?" warning is not a valid
impedance result. Fixture-dependent limitations in DD3 still apply.

## DD4: communication and fault recovery

Before each F1 sweep, check PC Link response and confirm RAW mode.
Incomplete or ambiguous framing, excessive responses or missing prompt
are fatal to the connection. A complete but invalid measurement is
discarded; never combine it with a partial sweep. Each command has a
bounded timeout (up to about 35 seconds for a native 201-point scan).
Cancel/disconnect waits for the current native command boundary rather
than interrupting a serial frame; no automatic re-enable of RAW or
reconnect after a fatal F1 fault. If connection is lost, re-enter PC Link
on the VNA, connect explicitly and verify/activate calibration again.
Changing connection or calibration during a measurement invalidates it.
No stale one-shot reading should be offered as a new calibrated result.

## DD5: building and packaging

From the source root, with Go 1.24.x, Git, NSIS 3.x (amd64-unicode)
and Windows PowerShell:

    go test .
    go vet .
    .\installer\build-rf-toolbox.ps1

Use -SkipInstaller for a portable build without NSIS. For a specific
makensis.exe, pass -Makensis followed by its full path. Artifacts in
dist: executable, Windows ZIP, Setup EXE, corresponding source ZIP,
SHA256SUMS.txt. The script uses the current clean tracked Git commit.
The GitHub Actions RF Toolbox workflow builds and uploads artifacts for
rf-toolbox-compat; it does not create or publish a release automatically.
Windows runs the native tests and builds the portable and source archives
with `build-rf-toolbox.ps1 -SkipInstaller`. After both test jobs pass,
the separate Debian 13 packaging job verifies their hashes and source
commit, extracts the exact Windows executable from the portable ZIP,
and runs the unchanged AMD64-Unicode NSIS installer script using Debian's
native x64 stubs and plugins. The final artifact contains the portable ZIP,
installer, matching source ZIP and SHA256SUMS.txt; the short-lived
Windows-input artifact is only an intermediate. The published RC1 tag and
validated binaries are not replaced by a new CI run.
A source ZIP and GPL license accompany distribution of the binaries.

## RC1 acceptance checklist (retained for reproducible regression)

- RF TOOLBOX DEMO: sweep, calibration, cable, coax, TDR, choke, CSV/S1P/S2P.
- F1: connect / disconnect / reconnect, with existing calibrations retained
  but inactive on reconnect. Confirm RAW then activate and check CAL again.
- During a slow segmented sweep, unplug USB and confirm an error, no new
  partial result, explicit reconnect, fresh complete measurement.
- During a calibration step, disconnect; no partial calibration can be
  saved. Start over with OPEN and complete SOL + ISOLATION + THRU.
- Compare the known CW filter (4.431–4.433 MHz; DD2 reference: roughly
  409 Hz width, 5.51 dB insertion loss), 1 m RG-58 Cable Check/TDR,
  Coax Test (~49.2 ohm at equal planes), and HF EFHW choke.
- Verify HF choke results; VHF lead compensation requires a suitable
  fixture and remains unverified on physical hardware.
- Verify Windows Setup, shortcuts, launch, upgrade and uninstall; data
  and exports must remain. Test the portable ZIP as well.
- Pre-release publication accepted by the maintainer; use the original
  validated Windows binaries, not a new build.
