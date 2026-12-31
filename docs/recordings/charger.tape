# The forms of `vevse tui`, for two pictures of the website. No station runs.
# See README.md.
Output website/static/video/charger.mp4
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

Hide
Type "clear; vevse tui --config examples/car-park.yml" Enter
Sleep 3s
Show
# 0 to 3 s: the form of a fleet.
Type "n"
Sleep 3s
Escape
# From 4 s: the form of a station, with a type of charger.
Type "s"
Down 2
Right 7
Down 4
Type "examples/station.json"
Up 4
Sleep 4s
Escape
