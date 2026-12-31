# One station by hand: `A` opens the list of what can happen at a charger.
# See README.md.
Output website/static/video/actions.mp4
Set Shell bash
Set FontFamily "JetBrains Mono"
Set Theme "Catppuccin Mocha"
Set Framerate 15
Set TypingSpeed 45ms
Set Padding 16
Set FontSize 20
Set Width 1600
Set Height 1050
Env PS1 "$ "

Hide
Type "sed 's/cp001/cp020/; s/1\.6/2.0.1/' examples/station.json >/tmp/cp020.json" Enter
Type "vevse station start --profile /tmp/cp020.json --relay --current 16; clear" Enter
Sleep 10s
Type "vevse tui" Enter
Sleep 3s
Show
Type "A"
Sleep 3s
# A session: the car comes, and the driver shows a card.
Enter
Sleep 1s
Type "AABBCCDD"
Sleep 500ms
Enter
Sleep 7s
# Somebody presses the emergency stop, and releases it.
Type "G"
Sleep 500ms
Type@60ms "kkkkkkkkkkkkkkkkkkkkkkkkk"
Sleep 2s
Enter
Sleep 6s
Enter
Sleep 7s
# The driver stops, but the lock does not open.
Type "g"
Sleep 500ms
Type@350ms "jjjj"
Sleep 2s
Enter
Sleep 9s
Type "q"
Sleep 1s
Hide
Type "vevse station stop --station cp020" Enter
Sleep 2s
