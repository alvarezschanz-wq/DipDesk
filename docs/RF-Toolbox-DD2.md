# DipDesk RF Toolbox — DD2 (host calibration)

DD1 baseline: f322c0a, physically accepted by LU1WBA on 2026-12-26.
Applies only to the original NanoVNA-F1 with the compatible RF Toolbox RC4 PC
Link protocol 0.3.0. No firmware update or firmware write is needed.
DD2 commit 7d942ef was physically accepted by LU1WBA on 2026-12-26.
Calibration and CW filter measurement succeeded after restarting the instrument
following an initial OPEN/SHORT mismatch. This is functional acceptance, not
an RF accuracy certification or an upstream release. See DD3 for cable tools.

## Measurement model

PC Link stays RAW throughout. Calibration is a strictly separate F1 profile.
At each actual returned integer-Hz grid point, OPEN, SHORT and LOAD use ideal
standards at 50 Ω:

    Ed = Mload
    O = Mopen - Ed; S = Mshort - Ed
    Es = (O + S)/(O - S)
    Er = -2 O S/(O - S)
    S11 = (M11 - Ed)/(Er + Es*(M11 - Ed))

For two-channel measurements, separately acquired ISOLATION (two 50 Ω loads,
one at each port; no connection between ports) and THRU (the reference
connection) define:

    Ex = Miso; Et = Mthru - Ex
    S21 = (M21 - Ex)/Et

This is the F1 RF Toolbox forward isolation/tracking model, **not** full
two-port SOLT, not the H4 model with an S11-dependent transmission correction.
The same assumptions about ideal standards and reference plane apply; adapter
or cable changes, temperature drift and mismatch can degrade accuracy.

The exact measured frequency vector is stored. Interpolation between adjacent
complex error terms is allowed only inside a single F1 harmonic band; no
extrapolation, no crossing 270/540/810 MHz, and exact samples take priority.
Use a matching grid for best results, particularly near transitions. A sweep
with any uncovered point, or S21 without a complete S21 calibration, is RAW
in its entirety. Singular/non-finite corrected samples reject the sweep; no
artificial repair or partial correction. The heuristic wrong-standard check
is helpful but cannot prove all standards were fitted correctly. Invalid
standards cannot be forced through the wizard. THRU must exceed the isolation
signal by at least 5 times at each point and have non-negligible tracking.

New calibrations are active in the current connection and persisted as JSON
in the separate rf-toolbox-f1/calibrations folder (demo data separate).
Existing saved calibrations are inactive after each reconnect: the firmware
does not expose a dependable unique instrument identifier. Activate only when
the instrument and reference hardware are unchanged. Disable or delete a
record under Calibrate. Earlier files are retained when creating a new
calibration. The narrowest applicable active calibration is selected, then
the densest grid and newest file. Other device families retain upstream
calibration behavior.

## Compile and run (Windows PowerShell)

    go test -run RFToolbox -v .
    go test .
    go build -ldflags="-H=windowsgui" -o DipDesk-RF-Toolbox-DD2.exe .
    .\DipDesk-RF-Toolbox-DD2.exe -data "$env:LOCALAPPDATA\DipDesk-RFToolbox-DD2" -out "$env:USERPROFILE\Documents\DipDesk-RFToolbox-DD2"

Using a separate data folder avoids modifying DD1 or original DipDesk data.
Close other serial applications and enter PC Link (USB) on the F1.

## Physical validation in order

1. RF TOOLBOX DEMO: Calibrate > Custom range 4.431–4.433 MHz, 401 points,
   2 averages, Include PORT 2. Choose the matching demo part for each of the
   five steps (LOAD is used again for ISOLATION), then verify 20 dB attenuator
   in Filter / S21, CAL · DD2 status, approximately -20 dB and low reflection.
   Demo is synthetic, not physical validation.
2. Connect F1; repeat the same narrow calibration:
   - OPEN on CH0/S11.
   - SHORT on CH0/S11.
   - LOAD on CH0/S11.
   - ISOLATION: separate suitable 50 Ω loads on CH0 and CH1, no cable joining
     them. If only one load is available, do SOL-only and obtain a second
     suitable load before testing S21 calibration.
   - THRU: remove both loads and join CH0/CH1 with the reference cable.
   Keep the reference plane and cable/adapter configuration consistent.
3. Filter / S21, same endpoints and 401 points. Reattach THRU and verify
   approximately 0 dB and reference phase near zero; test an independent
   known 10/20 dB passive matched attenuator and verify S21 magnitude/phase
   against its expected characteristics or a reference instrument. Reattach
   LOAD, OPEN and SHORT independently; verify S11, SWR, Smith chart with
   appropriate frequency range and compare real/imaginary values to a
   separately calibrated instrument session. LOAD, OPEN and SHORT
   should read near 0, +1 and -1 respectively (complex S11).
4. Repeat with the 4.432 MHz CW filter used for DD1, 401 points and same
   reference plane. Export CSV and S2P with calibrated and then RAW data
   (disable calibration), compare insertion loss, center, bandwidth and phase
   with NanoVNA Saver or standalone firmware calibrated independently.
   S12 and S22 remain explicitly unmeasured zero placeholders in S2P.
   No predetermined insertion loss is assumed from the DD1 RAW screenshot.
5. Repeat at 201 and 801 points inside the calibrated range. Change one
   endpoint outside coverage: entire measurement must show RAW · DD2.
   Tune mode at an in-range frequency and away from range. Test a narrow
   calibration crossing each of 270/540/810 MHz: same grid calibrated;
   if interpolation would cross a transition, RAW or a newly matching
   calibration, never blend across the transition.
6. Disconnect/reconnect. Saved calibration must appear INACTIVE. Verify RAW,
   explicitly ACTIVATE after confirming same instrument and setup and verify
   CAL · DD2. Disable and verify RAW again. Repeat without Include PORT 2:
   SOL-only works for S11 but a combined S11/S21 sweep remains RAW.
7. Try wrong standards, unplug during a calibration step and cancel during
   acquisition: no partial calibration should be saved. Reconnect and redo.
   Regress original H4 demo and V2 demo workflows, file loading and exports.

Frequency labels in the narrow filter display carry up to nominal integer-Hz
precision, not a claim of oscillator accuracy. Cable Check, Coax Test, Choke
Check, and RF Toolbox F2/F3/H4 profile enablement remain deferred.

## Candidate evidence

Go 1.24.11: 42 passing test events including strict calibration math,
harmonic boundaries, invalid standards and THRU, end-to-end demo PC Link
wizard, 201/401/801-point sweeps, tune, persisted records, reactivation and
profile separation. Go vet and Node JavaScript syntax checks passed.
Windows amd64 cross-build succeeded. Browser rendering could not be run in
the build environment (Chromium executable missing); user-side UI and
physical F1 validation are pending.
