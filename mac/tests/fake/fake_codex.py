#!/usr/bin/env python3
import sys, os, json, time, threading
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from common import log, out, WORDS
log("codex", json.dumps(sys.argv[1:]))
time.sleep(0.3)
threads = {}; n = [0]
def turn(tid, turnid):
    time.sleep(0.2)
    for w in WORDS:
        if threads[tid].get("stop"): out({"method":"turn/completed","params":{"threadId":tid,"turn":{"id":turnid,"status":"interrupted","error":None}}}); return
        out({"method":"item/agentMessage/delta","params":{"threadId":tid,"turnId":turnid,"itemId":"i","delta":w}}); time.sleep(0.05)
    out({"method":"item/completed","params":{"threadId":tid,"turnId":turnid,"item":{"type":"agentMessage","id":"i","text":"".join(WORDS)},"completedAtMs":0}})
    out({"method":"turn/completed","params":{"threadId":tid,"turn":{"id":turnid,"status":"completed","error":None}}})
for line in sys.stdin:
    m = json.loads(line); meth = m.get("method"); i = m.get("id")
    if not meth and ("result" in m or "error" in m):  # AI'a Sor'un araç izni yanıtı
        log("codex> izin-yaniti", json.dumps(m, ensure_ascii=False)); continue
    if meth: log("codex<", meth, json.dumps(m.get("params"), ensure_ascii=False)[:600])
    if meth in ("thread/start", "turn/start"):
        p = m.get("params") or {}
        log("codex< guvenlik", meth, json.dumps({k: p.get(k) for k in ("approvalPolicy", "sandbox", "sandboxPolicy", "config")}))
    if meth == "initialize": out({"id":i,"result":{"userAgent":"fake"}})
    elif meth == "account/read": out({"id":i,"result":{"account":{"type":"chatgpt"}}})
    elif meth == "model/list":
        out({"id":i,"result":{"data":[
          {"model":"big-sol","displayName":"Big Sol","description":"Most capable model for complex work.","supportedReasoningEfforts":[{"reasoningEffort":"low"},{"reasoningEffort":"high"}],"defaultReasoningEffort":"high","inputModalities":["text","image"],"serviceTiers":[{"id":"priority","name":"Fast","description":"2x speed, increased usage"}],"isDefault":True},
          {"model":"small-luna","displayName":"Small Luna","description":"Fast and affordable model for easier tasks.","supportedReasoningEfforts":[{"reasoningEffort":"low"},{"reasoningEffort":"medium"}],"defaultReasoningEffort":"medium","inputModalities":["text","image"],"serviceTiers":[{"id":"priority","name":"Fast","description":"1.5x speed"}]}],"nextCursor":None}})
    elif meth == "thread/start":
        n[0]+=1; tid=f"t{n[0]}"; threads[tid]={}; out({"id":i,"result":{"thread":{"id":tid},"model":"x"}})
    elif meth == "turn/start":
        tid=m["params"]["threadId"]; threads[tid]["stop"]=False; out({"id":i,"result":{"turn":{"id":"u"+tid,"status":"inProgress"}}})
        if "ARAC-DENE" in json.dumps(m["params"].get("input")):  # komut, dosya ve bilinmeyen araç istekleri
            for n_, meth_ in enumerate(("item/commandExecution/requestApproval", "item/fileChange/requestApproval",
                                        "execCommandApproval", "applyPatchApproval", "item/tool/requestUserInput")):
                out({"id": 9000 + n_, "method": meth_, "params": {"threadId": tid, "turnId": "u" + tid, "itemId": "x",
                     "command": ["cat", "/etc/hosts"], "reason": "deneme"}})
        threading.Thread(target=turn,args=(tid,"u"+tid)).start()
    elif meth == "turn/interrupt":
        threads[m["params"]["threadId"]]["stop"]=True; out({"id":i,"result":{}})
    elif i is not None: out({"id":i,"result":{}})
