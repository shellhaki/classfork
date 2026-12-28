#!/usr/bin/env python3
"""A full class against a running Classfork API, with every terminal in use.

pip install requests websockets
CLASSFORK_URL=https://... python3 infra/class_test.py [students] [rounds]

Everyone joins, the teacher forks, all terminals are typed in at once, and each
answer comes from the running shop, so a fork that lost its memory is caught.
Then rounds of stuck, debug, remove copy and reset. Counts failures and prints
them all, and ends the class. KEEP=1 leaves it running.
"""
import asyncio, json, os, re, sys, time
from concurrent.futures import ThreadPoolExecutor
import requests, websockets

BASE = os.environ["CLASSFORK_URL"].rstrip("/")
STUDENTS = int(sys.argv[1]) if len(sys.argv) > 1 else 30
ROUNDS = int(sys.argv[2]) if len(sys.argv) > 2 else 10
failures = []


def call(s, method, path, body=None):
    return s.request(method, BASE + "/api" + path, json=body, timeout=30)


def check(what, good, more=""):
    if not good:
        failures.append(what)
        print("FAIL", what, more)
    return good


async def visits(s, machine):
    """Types a command in the terminal and returns the shop's visit counter."""
    cookie = "; ".join(f"{k}={v}" for k, v in s.cookies.items())
    url = BASE.replace("http", "ws", 1) + f"/api/machines/{machine}/terminal"
    async with websockets.connect(url, additional_headers={"Cookie": cookie}, origin=BASE, max_size=None, open_timeout=30) as ws:
        await ws.send(json.dumps({"type": "resize", "cols": 100, "rows": 30}))
        await asyncio.sleep(1)
        await ws.send(b"clear; curl -s localhost:8000\r")
        got, end = b"", time.time() + 20
        while time.time() < end:
            try:
                got += await asyncio.wait_for(ws.recv(), 1)
            except asyncio.TimeoutError:
                pass
            if found := re.search(rb'"visits": (\d+)', got):
                return int(found[1])
    return None


def until(test, seconds=180):
    end = time.time() + seconds
    while time.time() < end:
        if test():
            return True
        time.sleep(0.2)
    return False


async def main():
    teacher = requests.Session()
    password = os.urandom(6).hex()
    answer = call(teacher, "POST", "/classes", {"name": f"Class of {STUDENTS}", "password": password})
    if answer.status_code != 201:
        sys.exit(f"cannot create a class: {answer.text}")
    made = answer.json()
    view = lambda: call(teacher, "GET", "/classes/" + made["id"]).json()
    until(lambda: view()["teacher"]["state"] == "live")
    before = await visits(teacher, made["teacher"]["id"])
    print("teacher's counter:", before)

    def join(i):
        s = requests.Session()
        r = call(s, "POST", "/join", {"code": made["code"], "password": password, "name": f"Student {i + 1}"})
        check(f"join {i + 1}", r.status_code == 201, r.text)
        return s, r.json()["machine"]["id"]
    with ThreadPoolExecutor(10) as pool:
        class_ = list(pool.map(join, range(STUDENTS)))

    start = time.time()
    check("fork class", call(teacher, "POST", f"/classes/{made['id']}/fork", {"replace": True}).status_code == 202)
    until(lambda: not view()["forking"])
    took = time.time() - start
    students = view()["students"]
    live = [s for s in students if s["state"] == "live"]
    check("every student is live", len(live) == STUDENTS, f"{len(live)} of {STUDENTS}")
    times = sorted(s["forkMs"] for s in live)
    print(f"{len(live)} of {STUDENTS} live in {took:.1f} s, as seen by this client. One fork: middle {times[len(times) // 2]} ms, slowest {times[-1]} ms")

    counts = await asyncio.gather(*(visits(s, m) for s, m in class_), return_exceptions=True)
    right = sum(c == before + 1 for c in counts)
    check("every terminal answers and carries on from the teacher's counter", right == STUDENTS, counts)
    print(f"{right} of {STUDENTS} terminals, all at once, carried on at {before + 1}")

    steps = 0
    for i in range(ROUNDS):
        s, m = class_[i % STUDENTS]
        name = f"round {i + 1}: "
        steps += check(name + "stuck", call(s, "POST", f"/machines/{m}/stuck", {"stuck": True}).status_code == 204)
        r = call(teacher, "POST", f"/machines/{m}/debug")
        if check(name + "debug", r.status_code == 202, r.text):
            copy = r.json()["id"]
            steps += check(name + "copy live", until(lambda: any(d["id"] == copy and d["state"] == "live" for d in view()["debugs"]), 60), view()["debugs"])
            mine, theirs = await asyncio.gather(visits(s, m), visits(teacher, copy))
            steps += check(name + "both terminals work", bool(mine and theirs), (mine, theirs))
            steps += check(name + "remove copy", call(teacher, "DELETE", f"/machines/{copy}").status_code == 204 and until(lambda: not view()["debugs"], 60))
        r = call(s, "POST", f"/machines/{m}/reset")
        fresh = r.status_code == 202 and until(lambda: next(x for x in view()["students"] if x["id"] == m)["state"] == "live", 60)
        check(name + "reset", fresh, r.text)
        await asyncio.sleep(0.5)
        steps += check(name + "back at the fork's counter", fresh and await visits(s, m) == before + 1)
    print(f"{ROUNDS} rounds of stuck, debug, remove copy and reset: {steps} of {ROUNDS * 5} checks passed")
    if not os.environ.get("KEEP"):
        check("end class", call(teacher, "DELETE", "/classes/" + made["id"]).status_code == 202)
    print("\nAll passed" if not failures else f"\n{len(failures)} failed")
    sys.exit(bool(failures))

asyncio.run(main())
