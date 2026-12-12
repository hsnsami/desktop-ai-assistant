import json, sys, time, os
LOG = os.path.join(os.path.dirname(os.path.abspath(__file__)), "calls.log")
def log(*a):
    with open(LOG, "a") as f: f.write(" ".join(str(x) for x in a) + "\n")
def out(m):
    sys.stdout.write(json.dumps(m, ensure_ascii=False) + "\n"); sys.stdout.flush()
WORDS = ["Bu ", "sahte ", "bir ", "cevaptır. ", "İkinci ", "cümle."]
