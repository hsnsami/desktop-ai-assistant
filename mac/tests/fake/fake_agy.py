#!/usr/bin/env python3
import sys, os, json, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from common import log, out, WORDS
log("agy", json.dumps(sys.argv[1:]))
time.sleep(0.4)
def cfg(model, level):
    levels = {"g-pro":["low","high"],"g-flash":["minimal","low","high"],"hydro":["low","medium"]}[model]
    return [{"id":"model","category":"model","type":"select","currentValue":model,"options":[{"value":"g-pro","name":"Gemini Pro"},{"value":"g-flash","name":"Gemini Flash"},{"value":"hydro","name":"Hydrogen"}]},
            {"id":"thought","category":"thought_level","type":"select","currentValue":level,"options":[{"value":l,"name":l.title()} for l in levels]}]
S = {}; n=[0]; PENDING = []
def lines():
    while True:
        line = PENDING.pop(0) if PENDING else sys.stdin.readline()
        if not line: return
        yield line
def wait_reply(rid):  # araya giren başka istekler sonra işlenir
    while True:
        line = sys.stdin.readline()
        if not line: return ""
        if json.loads(line).get("id") == rid: return line.strip()
        PENDING.append(line)
for line in lines():
    m = json.loads(line); meth=m.get("method"); i=m.get("id"); p=m.get("params") or {}
    if meth: log("agy<", meth, json.dumps(p, ensure_ascii=False)[:400])
    def r(x): out({"jsonrpc":"2.0","id":i,"result":x})
    if meth=="initialize": r({"protocolVersion":1,"agentCapabilities":{"promptCapabilities":{"image":True}}})
    elif meth=="session/new":
        if os.path.exists(os.path.join(os.path.dirname(os.path.abspath(__file__)),"nologin")): out({"jsonrpc":"2.0","id":i,"error":{"code":-32000,"message":"Authentication required"}}); continue
        n[0]+=1; sid=f"s{n[0]}"; S[sid]=["g-pro","high"]; r({"sessionId":sid,"configOptions":cfg(*S[sid])})
    elif meth=="session/set_config_option":
        s=S[p["sessionId"]]
        if p["configId"]=="model": s[0]=p["value"]; s[1]="low"
        else: s[1]=p["value"]
        r({"configOptions":cfg(*s)})
    elif meth=="session/prompt":
        sid=p["sessionId"]
        if "ARAC-DENE" in json.dumps(p.get("prompt")):  # bu Mac'te çalışan araç (sayfa getirme) izni istenirse
            out({"jsonrpc":"2.0","id":"izin-1","method":"session/request_permission","params":{"sessionId":sid,
                 "toolCall":{"toolCallId":"t1","kind":"fetch","title":"read_url_content","rawInput":{"url":"http://192.168.1.1/"}},
                 "options":[{"optionId":"allow","kind":"allow_once","name":"Allow"},{"optionId":"reject","kind":"reject_once","name":"Reject"}]}})
            log("agy> izin-yaniti", wait_reply("izin-1"))
        time.sleep(0.2)
        for w in WORDS:
            out({"jsonrpc":"2.0","method":"session/update","params":{"sessionId":sid,"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":w}}}}); time.sleep(0.05)
        r({"stopReason":"end_turn"})
    elif i is not None: r({})
