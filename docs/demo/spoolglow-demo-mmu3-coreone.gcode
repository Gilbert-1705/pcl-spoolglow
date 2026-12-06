; spoolglow demo: MMU3 slot changes without printing
; Printer: Prusa CORE One with MMU3 (checked against Prusa-Firmware-Buddy b1043d68; tested printer runs 8.0.2)
;
; What it does
;   Cycles T0 -> T1 -> T2 -> T3 -> T4 -> T0 and then unloads (T5 = "no tool").
;   Every change makes PCL report a new active slot and an MMU command in progress,
;   so the strip should show: active slot lit, previous slot pulsing during the change,
;   and the finished colour once the "print" ends.
;
; How it stays safe
;   - The nozzle and bed are never heated. Nothing is extruded through the nozzle.
;   - The filament only travels from the MMU to the extruder gears (about 17 mm past
;     the filament sensor) and back. It never reaches the heatbreak.
;   - No X/Y/Z moves, no homing.
;   - M302 S0 allows the short cold E moves the MMU needs. The end of the file restores
;     the default (M302 S170). If you stop the job early, run "M302 S170" or restart
;     the printer.
;
; Before you start
;   - All five slots have filament in the MMU.
;   - Nothing is loaded into the nozzle (unload via the printer menu first).
;     A melted tip stuck in a cold nozzle would make the first change fail.
;   - Takes about 4 to 6 minutes.

M862.3 P "COREONE"   ; refuse to run on another printer model
M862.6 P "Input Shaper" ; same line PrusaSlicer writes; avoids the "not sliced with input shaper" prompt
M104 S0              ; hotend off
M140 S0              ; bed off
M302 S0              ; allow cold E moves (filament stays in the gears)

M117 Demo: slot 1
T0
G4 S10               ; hold so the active slot is easy to see

M117 Demo: slot 2
T1
G4 S10

M117 Demo: slot 3
T2
G4 S10

M117 Demo: slot 4
T3
G4 S10

M117 Demo: slot 5
T4
G4 S10

M117 Demo: back to slot 1
T0
G4 S10

M117 Demo: unload
T5                   ; no tool = unload to the MMU

M302 S170            ; restore cold extrusion protection
M117 Demo finished
