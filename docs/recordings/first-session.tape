# One OCPP 1.6 session: start a station, run a script, read the messages.
# See README.md.
Output website/static/video/first-session.mp4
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

Type "vevse station start --profile examples/station.json" Enter
Sleep 4s

Hide
Type "tmux -f /dev/null new -d -s rec 'tput rmam; vevse messages --station cp001'" Enter
Type "tmux set -g status off; tmux set -g pane-border-status top; tmux set -g pane-border-format ' #{pane_title} '" Enter
Type "tmux select-pane -T 'vevse messages --station cp001'; tmux split-window -v -l 11 'bash --norc'; tmux select-pane -T 'commands'; clear; tmux attach" Enter
Sleep 1s
Type "PS1='$ '; clear" Enter
Sleep 500ms
Show

Sleep 6s
Type "cat examples/session.txt" Enter
Sleep 4s
Type "clear" Enter
Type "vevse run examples/session.txt --station cp001 --id AABBCCDD --speed 10"
Sleep 1s
Enter
Sleep 38s
Type "vevse station stop --station cp001" Enter
Sleep 4s
Hide
Type "tmux kill-server" Enter
