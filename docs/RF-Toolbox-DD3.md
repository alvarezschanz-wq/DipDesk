# DipDesk RF Toolbox — DD3 (calibrated cable tools and distance-domain reflection)

Base: 7d942ef (DD2, accepted by LU1WBA on 2026-12-26). Target: original
NanoVNA-F1, DipStick RF Toolbox RC4 PC Link 0.3.0. No firmware change. Existing
DD2 F1 calibration storage/profile is retained; explicitly activate a saved
record only if the same device, adapters, cables and reference planes are in
use. Other NanoVNA profiles retain their existing tools.

## DD2 physical evidence (reported by LU1WBA)

- SOL + ISOLATION + THRU completed; the CW filter was correctly displayed in
  CAL mode (4.431–4.433 MHz, 201 points).
- Screenshot: insertion loss 5.51 dB at 4.432210 MHz, center 4.432321 MHz,
  -3 dB width 409 Hz, Q 10825.26.
- Initial OPEN/SHORT mismatch cleared after resetting the NanoVNA-F. It was
  not reproduced afterwards. Cause not established; not evidence of a DD2 fix.
- Branch pushed: 7d942ef. DD3 is the historical candidate described below; see its physical acceptance record next.

## DD3 physical acceptance (reported by LU1WBA, 2026-12-26)

- Calibration presets completed without errors.
- Cable Check: RG-58 nominal 1 m, OPEN 1.00 m; SHORT initially
  1.04 m with an extra approximately 4 cm short adapter.
- Coax Test initially rejected inconsistent reference planes. With the
  OPEN and SHORT at the same physical plane, it succeeded: 49.2 ohm.
- TDR / Distance located the end of the same 1 m RG-58.
- Choke Check: home-made fixture, EFHW choke, coherent HF results
  (160–12 m about 30–44 dB blocking; 10 m 29 dB). The screenshot
  reports 6 m with leads included and 2 m as "leads?". HF functional
  validation accepted by LU1WBA; compensated VHF measurement remains
  unverified on physical hardware.
- DD3 baseline: 5168568. These observations establish functional
  acceptance, not instrument accuracy certification.

## Calibration and tools

| Purpose | Calibration | Recommended points | Include PORT 2 |
|---|---|---:|---|
| Cable Check, Coax Test | HF all bands (1.5–31 MHz) | 401 | Not required |
| Short cable refinement, loss at VHF/UHF | VHF / UHF (45–475 MHz) | 801 | Not required |
| LoRa losses | LoRa / 33cm (800–1000 MHz) | 401 | Not required |
| 23cm losses | 23cm (1240–1300 MHz) | 401 | Not required |
| Choke Check (HF) | HF all bands | 401 | Yes |
| Choke Check (6m, 2m), READ LEADS | VHF / UHF | 801 | Yes |
| TDR / Distance | TDR (1.5–200 MHz) | 801 | Not required |

A valid active calibration that covers the tool's range can also be used.
Cable, coax and TDR acquire the selected calibration's **entire original
integer-Hz grid**, then crop if necessary. At least 32 samples must be in the
requested range. The corrected grid must match exactly; no raw substitution is
allowed, including at the F1 harmonic transitions. Optional cable loss ranges
are left blank when not calibrated or not usable. Coax OPEN and SHORT bind to
the same record, grid and connection; reconnecting, starting a calibration,
activation/deletion or a regional change invalidates the measurement pair
and lead compensation. Choke Check measures the exact band center with
forward S21 calibration, selecting one applicable record per band group;
DD2 interpolation only within a harmonic band. Lead subtraction is unchanged
in principle, but numerical/fixture limits return no impedance reading.

### Interpretation and limitations

- Cable length is from phase slope (round-trip delay), using your VF.
  The nominal unambiguous one-way distance is c VF / (4 max frequency step).
  Phase alias can produce a plausible but wrong delay; do not rely on a
  reading beyond the expected distance range. Short-cable VHF refinement is
  used only when it agrees with HF. Loss is estimated as half the return
  loss, valid principally for a 50 ohm line with an OPEN or SHORT at the
  far end. The actual sample frequency appears in the loss table/CSV.
- Coax impedance uses the existing square-root open/short method, so it is
  approximate for mismatched/lossy/nonuniform lines; a short measurement
  must agree with the open delay. Measure physical length accurately for VF.
- Choke fixture limitations, not measured impedance: a nominal -60 dB
  numerical/dynamic-range screening threshold is used. This is not a
  calibrated instrument noise-floor specification. Do not report impedance
  from a limit or invalid fixture result.
- TDR / Distance is a **bandpass impulse magnitude** of calibrated complex
  S11 (Hann taper, trapezoidal quadrature on the actual grid), not a lowpass
  step response, DC extrapolation or absolute impedance profile. The iFFT-like
  sign is positive for negative reflection phase slope. One-way distance is
  c VF t / 2. Nominal resolution c VF / (2 bandwidth) is not the actual
  two-reflection separation criterion; Hann broadens the impulse. Conservative
  distance limit c VF / (4 max frequency step). A peak may be the reference
  plane or cable end, not necessarily a fault. Peaks below -60 dB are shown
  as unresolved; check the real noise floor and calibration. The dB graph
  is an impulse magnitude, not directly comparable to a single S11 bin.

For the suggested TDR band, 801 points, VF 0.66: nominal resolution about
0.50 m (Hann main lobe broader), unambiguous one-way range about 199 m.
Increase points to extend distance; increase bandwidth to improve nominal
resolution (subject to F1 usable calibrated bandwidth).

## Build and test on Windows

Close previous DipDesk. From the repository, after importing the DD3 bundle:

    go test .
    go build -ldflags="-H=windowsgui" -o DipDesk-RF-Toolbox-DD3.exe .
    .\DipDesk-RF-Toolbox-DD3.exe

If DD2 was run with custom -data/-out flags, repeat those same flags to
reuse its saved data. Start with demo RF Toolbox before connecting hardware.
For physical testing activate known-valid records or calibrate fresh.

1. Regression: CW filter using DD2-style calibration, same span, 201 points.
2. Calibrate HF SOL. Cable Check: a known-length RG-58, end open, select correct
   VF and meters; verify length. Short the end and confirm SHORT/distance.
   A 50 ohm load at the far end should not yield a valid cable length when
   reflection is low. No false loss values in uncalibrated bands.
3. Coax Test: same cable open, then short; enter actual length and verify
   approximate Z0 and VF. Try RG-6 with good 75 ohm cable adapters if available.
   Change/reconnect/disable calibration between steps; redo OPEN required.
4. Choke Check: calibrate HF and VHF/UHF including PORT 2, using two 50 ohm
   loads for ISOLATION, appropriate THRU. Connect through common-mode shield
   path, never the two ends of the center conductor. Test bare THRU, open
   fixture, known series resistor/choke. READ LEADS joined, then parted,
   then measure DUT. Unresolved transmission must not appear as numeric Z.
5. TDR: calibrate TDR preset with 801 points, connect a known cable at CH0
   with far end open or short. Select the TDR calibration, actual VF and
   MEASURE. Check reflection at cable length and marker/zoom/CSV. A matched
   load should suppress the terminal reflection. Verify a second known
   discontinuity if possible. Compare in RF Toolbox TDR or independent
   analyzer with similar bandwidth/window/VF, not a different transform.
6. Repeat disconnect/reconnect (no active calibration automatically), and
   activate records only with unchanged reference planes. Check all original
   demo views; H4/V2 behavior is unchanged by the F1-only routes.

## Automated acceptance

DD3 tests exercise the synthetic RC4 PC Link through real parser, calibration
wizard and acquisition path, including 50 and 75 ohm cables, exact calibration
grid, missing/inactive standards, lead compensation, zero/THRU/fixture limits,
TDR matched load, two delayed reflections on nonuniform grid and cancellation.
These are simulated functional tests, not measurement accuracy certification.
