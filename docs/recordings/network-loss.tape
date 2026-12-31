# The connection breaks during a charge, and the car leaves before it is back.
# See README.md.
Output website/static/video/network-loss.mp4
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
# A station keeps the CSMS address of its first boot, so this one is new.
Type "sed s/cp001/cp020/ examples/station.json >/tmp/cp020.json" Enter
Type "vevse station start --profile /tmp/cp020.json --relay; clear" Enter
Sleep 8s
Type "tmux -f /dev/null new -d -s rec 'tput rmam; vevse messages --station cp020'" Enter
Type "tmux set -g status off; tmux set -g pane-border-status top; tmux set -g pane-border-format ' #{pane_title} '" Enter
Type "tmux select-pane -T 'vevse messages --station cp020'; tmux split-window -v -l 11 'bash --norc'; tmux select-pane -T 'commands'; clear; tmux attach" Enter
Sleep 1s
Type "PS1='$ '; clear" Enter
Sleep 500ms
Show

Type "vevse evse plug-in --station cp020 --evse 1" Enter
Sleep 2s
Type "vevse token present --station cp020 --evse 1 --id AABBCCDD" Enter
Sleep 5s
Type "vevse network down --station cp020" Enter
Sleep 4s
Type "vevse evse unplug --station cp020 --evse 1  # nothing reaches the CSMS" Enter
Sleep 6s
Type "vevse network up --station cp020  # now the station sends what it kept" Enter
Sleep 14s
Hide
Type "tmux kill-server" Enter
Type "vevse station stop --station cp020" Enter
Sleep 2s
