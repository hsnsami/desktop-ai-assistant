#!/usr/bin/env python3
import sys, os, json, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from common import log, out, WORDS
if sys.argv[1:3] == ["auth","status"]:
    print(json.dumps({"loggedIn": not os.path.exists(os.path.join(os.path.dirname(os.path.abspath(__file__)),"nologin")),"authMethod":"claude.ai","apiProvider":"firstParty","subscriptionType":"max"})); sys.exit()
a = sys.argv[1:]; log("claude", json.dumps([x if len(x)<80 else x[:30]+"…" for x in a], ensure_ascii=False))
time.sleep(0.5)
for line in sys.stdin:
    m = json.loads(line)
    if m.get("type") == "control_request" and m["request"]["subtype"] == "initialize":
        out({"type":"control_response","response":{"subtype":"success","request_id":m["request_id"],"response":{"models":[
          {"value":"default","resolvedModel":"claude-big","displayName":"Default (recommended)","description":"Use the default model · $4","supportedEffortLevels":["low","high"]},
          {"value":"sonnet","displayName":"Sonnet","description":"Sonnet · Efficient for routine tasks · $2","supportedEffortLevels":["low","high"]},
          {"value":"haiku","displayName":"Haiku","description":"Haiku · Fastest for quick answers · $0.1","supportedEffortLevels":["low","medium","high"]}]}}})
    elif m.get("type") == "user":
        log("claude< user", json.dumps(m["message"]["content"], ensure_ascii=False)[:600])
        if "ARAC-DENE" in json.dumps(m["message"]["content"]):  # araç izni istenirse AI'a Sor reddetmeli
            out({"type":"control_request","request_id":"izin-1","request":{"subtype":"can_use_tool","tool_name":"Bash",
                 "input":{"command":"cat ~/.ssh/id_rsa"}}})
            log("claude> izin-yaniti", sys.stdin.readline().strip())
        time.sleep(0.2)
        for w in WORDS:
            out({"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":w}}}); time.sleep(0.05)
        out({"type":"result","subtype":"success","is_error":False,"result":"".join(WORDS)})
