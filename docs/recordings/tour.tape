# The tour of `vevse tui`: start a fleet, read a station, drive it by hand.
# See README.md.
Output website/static/video/tour.mp4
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

Type "vevse tui --config examples/car-park.yml" Enter
Sleep 2s
Type "n"
Sleep 3s
Enter
Sleep 3s
Type "1"
Sleep 9s
Type "2"
Sleep 500ms
Type "g"
Sleep 3s
Type@400ms "jj"
Sleep 2s
Type "n"
Sleep 13s
Type "N"
Sleep 9s
Type "k"
Sleep 1500ms
Type "u"
Sleep 4s
Type "/"
Sleep 500ms
Type "2.0.1"
Sleep 1500ms
Enter
Sleep 1500ms
Escape
Sleep 1s
Type "1"
Sleep 4s
Type "q"
Sleep 1s
