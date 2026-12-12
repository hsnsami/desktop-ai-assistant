#!/usr/bin/env python3
"""helper.py'yi Swift uygulaması gibi sürer ve süreleri ölçer.
Kullanım: bench.py PROVIDER [--warm] [--followup] [--source METİN] [--question SORU] [--model M] [--effort E]"""
import json, subprocess, sys, time, threading, queue, argparse, os
ap = argparse.ArgumentParser()
ap.add_argument("provider"); ap.add_argument("--warm", action="store_true"); ap.add_argument("--followup", action="store_true")
ap.add_argument("--source", default="Fotosentez"); ap.add_argument("--question", default="Bu nedir?")
ap.add_argument("--followup-question", default="Kısaca neden önemli?")
ap.add_argument("--model", default=""); ap.add_argument("--effort", default="")
ap.add_argument("--helper", default=os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "src", "helper.py"))
ap.add_argument("--catalog", action="store_true", help="yalnızca katalog süresini ölç")
a = ap.parse_args()
T0 = time.monotonic()
p = subprocess.Popen([sys.executable, a.helper], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=sys.stderr, text=True)
ev = queue.Queue()
def rd():
    for l in p.stdout: ev.put((time.monotonic(), json.loads(l)))
threading.Thread(target=rd, daemon=True).start()
def send(m): p.stdin.write(json.dumps(m, ensure_ascii=False) + "\n"); p.stdin.flush()
def until(pred, timeout=120):
    end = time.monotonic() + timeout
    while True:
        t, m = ev.get(timeout=max(0.01, end - time.monotonic()))
        if m["type"] not in ("delta",): print(f"  [{t-T0:6.2f}s] {json.dumps(m, ensure_ascii=False)[:300]}")
        if pred(m): return t, m
t, _ = until(lambda m: m["type"] == "ready"); print(f"helper hazır: {t-T0:.2f}s")
if a.catalog:
    s = time.monotonic(); send({"op":"catalog","provider":a.provider})
    t, m = until(lambda m: m["type"] == "catalog"); print(f"katalog: {t-s:.2f}s fast={m.get('fastModel')}")
    sys.exit()
if a.warm:
    s = time.monotonic(); send({"op":"warm","provider":a.provider,"model":a.model,"effort":a.effort})
    t, m = until(lambda m: m["type"] == "warm"); print(f"ısınma: {t-s:.2f}s ok={m.get('ok')}")
    time.sleep(1.0)  # yedek oturum hazırlansın
def ask(rid, q, src):
    s = time.monotonic(); send({"op":"ask","id":rid,"conv":"c1","provider":a.provider,"model":a.model,"effort":a.effort,"source":src,"image":"","question":q,"history":""})
    first = None; text = ""
    while True:
        t, m = ev.get(timeout=150)
        if m.get("id") != rid:
            if m["type"] != "delta": print(f"  [{t-T0:6.2f}s] {json.dumps(m, ensure_ascii=False)[:200]}")
            continue
        if m["type"] == "delta":
            if first is None: first = t
            text += m["text"]
        elif m["type"] == "started": print(f"  başladı: {m.get('model')} / {m.get('effort')}")
        else:
            print(f"  {m['type']}: {m.get('text') or m.get('message')}")
            print(f"SONUÇ {rid}: ilk kelime {((first or t)-s):.2f}s, tam {t-s:.2f}s")
            return
ask("r1", a.question, a.source)
if a.followup: ask("r2", a.followup_question, a.source)
send({"op":"close","conv":"c1"}); p.stdin.close(); p.wait(timeout=10)
