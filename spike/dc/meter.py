import json,sys
for l in sys.stdin:
    try: name,act,rest=l.rstrip("\n").split(" ",2); p=json.loads(rest)
    except ValueError: continue
    if act not in("MeterValues","TransactionEvent"): continue
    e=p.get("evse",{}).get("id",p.get("connectorId")); i=p.get("transactionInfo",{})
    head=(name,p.get("eventType",""),p.get("triggerReason",""),e,p.get("seqNo"),i.get("chargingState",""),i.get("stoppedReason",""))
    ms=p.get("meterValue",[])[-1:]
    print(p.get("timestamp",ms[0]["timestamp"] if ms else "")[11:19],*head,[(s.get("measurand","")[:23],s.get("phase",""),s["value"]) for m in ms for s in m["sampledValue"]])
