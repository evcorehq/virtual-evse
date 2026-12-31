"""Minimal OCPP-J server for 1.6, 2.0.1 and 2.1. Prints what matters."""
import base64, hashlib, json, socket, struct, sys, threading, time, datetime
def exact(f,n):
    b=f.read(n)
    if len(b)<n: raise EOFError
    return b
def frame(t,op=1):
    p=t if isinstance(t,bytes) else t.encode(); n=len(p)
    return bytes([0x80|op])+(bytes([n]) if n<126 else b"\x7e"+struct.pack(">H",n))+p
def answer(a,p):
    now=datetime.datetime.utcnow().isoformat()[:19]+"Z"
    ok={"idTokenInfo":{"status":"Accepted"}}
    return {"BootNotification":{"currentTime":now,"interval":300,"status":"Accepted"},"Heartbeat":{"currentTime":now},
     "Authorize":{"idTagInfo":{"status":"Accepted"}} if "idTag" in p else ok,
     "StartTransaction":{"transactionId":1,"idTagInfo":{"status":"Accepted"}},
     "TransactionEvent":ok if "idToken" in p else {}}.get(a,{})
def serve(c):
    f=c.makefile("rb"); path=f.readline().split()[1].decode().split("/")[-1]; h={}
    while (l:=f.readline().strip()):
        k,v=l.split(b":",1); h[k.lower()]=v.strip()
    proto=h[b"sec-websocket-protocol"].split(b",")[0].strip()
    acc=base64.b64encode(hashlib.sha1(h[b"sec-websocket-key"]+b"258EAFA5-E914-47DA-95CA-C5AB0DC85B11").digest())
    c.sendall(b"HTTP/1.1 101 X\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+acc+b"\r\nSec-WebSocket-Protocol: "+proto+b"\r\n\r\n")
    while True:
        b0,b1=exact(f,2); n=b1&127
        if n==126: n=struct.unpack(">H",exact(f,2))[0]
        elif n==127: n=struct.unpack(">Q",exact(f,8))[0]
        m=exact(f,4); d=bytes(x^m[i%4] for i,x in enumerate(exact(f,n)))
        if b0&15==9: c.sendall(frame(d,10)); continue
        if b0&15==8: return
        t=json.loads(d); 
        if t[0]!=2: print(path,"ANSWER",json.dumps(t)[:600],flush=True); continue
        a,p=t[2],t[3]
        c.sendall(frame(json.dumps([3,t[1],answer(a,p)])))
        if a=="NotifyReport":
            for r in p.get("reportData",[]):
                if r["variable"]["name"] in("SupplyPhases","Power","ConnectorType"):
                    print(path,"REPORT",r["component"],r["variable"]["name"],r["variableAttribute"][0].get("value"),r.get("variableCharacteristics",{}).get("maxLimit"),flush=True)
        else: print(path,a,json.dumps(p),flush=True)
        if False:
            v=b"1.6" in proto; per=[{"startPeriod":0,"limit":30000.0}]; ts=datetime.datetime.utcnow().isoformat()[:19]+"Z"
            if v: sp={"connectorId":1,"csChargingProfiles":{"chargingProfileId":1,"stackLevel":0,"chargingProfilePurpose":"TxDefaultProfile","chargingProfileKind":"Absolute","chargingSchedule":{"startSchedule":ts,"chargingRateUnit":"W","chargingSchedulePeriod":per}}}; gc={"connectorId":1,"duration":600,"chargingRateUnit":"W"}; cl={}
            else: sp={"evseId":1,"chargingProfile":{"id":1,"stackLevel":0,"chargingProfilePurpose":"TxDefaultProfile","chargingProfileKind":"Absolute","chargingSchedule":[{"id":1,"startSchedule":ts,"chargingRateUnit":"W","chargingSchedulePeriod":per}]}}; gc={"evseId":1,"duration":600,"chargingRateUnit":"W"}; cl={"chargingProfileId":1}
            for t0,i,act,pl in ((26,"g1","GetCompositeSchedule",gc),(28,"set","SetChargingProfile",sp),(30,"g2","GetCompositeSchedule",gc),(48,"clear","ClearChargingProfile",cl)):
                threading.Timer(t0,lambda i=i,act=act,pl=pl:c.sendall(frame(json.dumps([2,i,act,pl])))).start()
        if False and b"1.6" not in proto:
            threading.Timer(5,lambda:c.sendall(frame(json.dumps([2,"r1","GetBaseReport",{"requestId":1,"reportBase":"FullInventory"}])))).start()
def one(c):
    try: serve(c)
    except (EOFError,OSError): pass
s=socket.create_server(("0.0.0.0",int(sys.argv[1])))
while True: threading.Thread(target=one,args=(s.accept()[0],),daemon=True).start()
