# The screens of `vevse tui`, for the pictures of the website. A fleet of
# examples/car-park.yml must run already. See README.md.
Output website/static/video/screens.mp4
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
Type "1"
Sleep 3s
Type "2"
Sleep 1s
Type "g"
Sleep 3s
Type "0"
Sleep 1s
Type "z"
Sleep 3s
Type "z"
Sleep 1s
Type "3"
Sleep 3s
Type "2"
Sleep 1s
Type "/"
Sleep 1s
Type "2.1"
Sleep 3s
Enter
Sleep 1s
Type "a"
Sleep 3s
Escape
Escape
Sleep 1s
Type "?"
Sleep 3s
Escape
Sleep 1s
Type ":"
Sleep 1s
Type "demand 10 1"
Sleep 3s
Escape
Sleep 1s
