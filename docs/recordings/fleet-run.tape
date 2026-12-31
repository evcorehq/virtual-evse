# `vevse fleet run`: three stations, one of each OCPP version. The wait for
# the sessions is cut. See README.md.
Output website/static/video/fleet-run.mp4
Set Shell bash
Set FontFamily "JetBrains Mono"
Set Theme "Catppuccin Mocha"
Set Framerate 15
Set TypingSpeed 45ms
Set Padding 16
Set FontSize 20
Set Width 1600
Set Height 900
Env PS1 "$ "

Type "vevse fleet list --config examples/fleet.yml" Enter
Sleep 2s
Type "vevse fleet run --config examples/fleet.yml --ramp 3s --sessions 1" Enter
Sleep 5s
Hide
Wait+Screen@120s /ANSWERS OF THE CSMS/
Sleep 1s
Show
Sleep 8s
