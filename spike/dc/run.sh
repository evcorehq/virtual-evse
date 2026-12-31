#!/bin/bash
# run.sh NAME:VERSION:EVSES ...
D=$PWD/spike/dc; W=/tmp/dc; mkdir -p $W; go build -o $W/vevse ./cmd/vevse; cd $W; export VEVSE_SERVER=127.0.0.1:50071
python3 $D/csms.py 9710 > csms.log 2>/dev/null & C=$!
./vevse serve --backend docker --image vevse:dc --data-dir $W/data --grpc $VEVSE_SERVER > serve.log 2>&1 & S=$!
sleep 2; P=""
for one in "$@"; do IFS=: read -r n v e <<<"$one"; id=$n-$v
 echo "{\"ocppVersion\":\"$v\",\"stationId\":\"$id\",\"csmsUrl\":\"ws://host.docker.internal:9710/\",\"vendor\":\"evcore\",\"firmwareVersion\":\"0.1\",\"meterInterval\":\"4s\"}" > $id.json
 ( timeout 70 ./vevse station start --profile $id.json --charger $n || exit; sleep 4
   for k in $(seq $e); do ./vevse evse plug-in --station $id --evse $k; ./vevse token present --station $id --evse $k --id AABBCC0$k & done; wait
   sleep 40; for k in 1 2; do o=$((3-k)); echo "$(date -u +%T) $id unplug $k"; ./vevse evse unplug --station $id --evse $k; sleep 25
    echo "$(date -u +%T) $id again $k"; ./vevse evse plug-in --station $id --evse $k; ./vevse token present --station $id --evse $k --id AABBCC0$k; sleep 35; done
   sleep 12; ./vevse station stop --station $id ) 2>&1 | grep -v '^$' & P="$P $!"
done
wait $P; kill $S $C; wait
echo "=== OCPP"; grep -v " MeterValues\|Heartbeat\|REPORT\|\"Updated\"" csms.log | cut -c1-420
echo "=== METER"; python3 $D/meter.py < csms.log
echo "=== REPORT"; grep REPORT csms.log
for f in $(ls -d data/*/*/everest.log data/*/everest.log data/*/*/*/everest.log 2>/dev/null); do echo "=== EVEREST $f"; sudo cat $f | sed 's/\x1b\[[0-9;]*m//g' | grep -v "Exi\|trace" | cut -c1-260 | tail -60; done
cat serve.log | tail -20
