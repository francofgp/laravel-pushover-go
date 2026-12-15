"""Random cases for a differential check of the port against the PHP package.

Replaces compat/cases.json with COUNT random cases. Then regenerate the fixtures with the PHP package and replay
them, as the nightly workflow does:

    python3 compat/fuzz.py 500 20261215
    rm compat/fixtures/*.json && php compat/php/generate.php
    go test -run TestEveryPHPFixtureMatches ./...

Don't commit what it writes: restore compat/ with git afterwards. The cases leave out the documented
differences: what Go can't express (ttl(0), a retry or expiry of 0, priority -3, which is Go's unset Priority,
and a priority(2) call that a later call overrides), and a key of the wrong length together with an invalid
emergency, which Go reports with the emergency error and PHP with the key's.

Usage, from the repository root: python3 compat/fuzz.py [count] [seed]
"""

import json
import random
import sys

worktree = "."
count = int(sys.argv[1]) if len(sys.argv) > 1 else 300
seed = int(sys.argv[2]) if len(sys.argv) > 2 else 1
rng = random.Random(seed)

KEY = "pushover-key-30characters-long"
TEXTS = ["Backup finished", "", "0", "00", " ", "Déjà vu ñandú 🚀", "<b>bold</b> & <i>it</i>", "line one\nline two",
         'quote " and \\ backslash', "x" * 1024, "tab\there", "\r\nCRLF", "=?utf-8?q?x?=", "--boundary--"]
URLS = ["https://example.com", "http://example.com/a?b=c&d=e", "", "0", "not a url"]
IMAGES = ["testdata/pixel.png", "testdata/not-an-image.txt", "testdata/missing.png", "", "0", "testdata"]
INTS = [1, 60, 600, 3600, 123456789, -5, 2147483648]


def text():
    return rng.choice(TEXTS)


def message():
    calls = [[rng.choice(["__construct", "create"]), text()]]
    for _ in range(rng.randint(0, 8)):
        kind = rng.choice(["content", "plain", "html", "monospace", "title", "time", "url", "sound", "image",
                           "priority", "lowestPriority", "lowPriority", "normalPriority", "highPriority",
                           "emergencyPriority", "callback", "ttl"])
        if kind in ("content", "title", "sound", "callback"):
            calls.append([kind, text() if kind != "callback" else rng.choice(URLS)])
        elif kind == "time":
            calls.append([kind, rng.choice([0, 1, 123456789, 2000000000, -86400])])
        elif kind == "url":
            calls.append([kind, rng.choice(URLS)] + ([text()] if rng.random() < 0.6 else []))
        elif kind == "image":
            calls.append([kind, rng.choice(IMAGES)])
        elif kind == "priority":
            p = rng.choice([-2, -1, 0, 1, 2, 3, 7])
            call = [kind, p]
            if rng.random() < 0.7:
                call.append(rng.choice(INTS))
                if rng.random() < 0.8:
                    call.append(rng.choice(INTS))
            calls.append(call)
        elif kind == "emergencyPriority":
            calls.append([kind, rng.choice(INTS), rng.choice(INTS)])
        elif kind == "ttl":
            calls.append([kind, rng.choice(INTS)])
        else:
            calls.append([kind])
    # PHP throws as soon as priority(2) lacks retry or expire, even if a later call changes the priority; a Go
    # struct only has its final state. Keep such a call only when it's the last one that sets the priority.
    setters = [i for i, c in enumerate(calls) if "riority" in c[0]]
    return [c for i, c in enumerate(calls)
            if not (c[0] == "priority" and c[1] == 2 and len(c) < 4 and setters and i != setters[-1])]


def route():
    if rng.random() < 0.4:
        return rng.choice([KEY, KEY, "", "0", "too-short", KEY + "x", "é" * 15, "é" * 30, " " * 30])
    calls = [[rng.choice(["withUserKey", "withGroupKey"]), rng.choice([KEY, "short", "", "0", "é" * 15])]]
    for _ in range(rng.randint(0, 4)):
        kind = rng.choice(["toDevice", "toDevice", "withApplicationToken"])
        if kind == "toDevice":
            if rng.random() < 0.4:
                calls.append([kind, rng.sample(["iphone", "desktop", "", "a,b", "pixel"], rng.randint(0, 3))])
            else:
                calls.append([kind, rng.choice(["iphone", "desktop", "", "a,b", "ñandú"])])
        else:
            calls.append([kind, rng.choice(["receiver-token", "", "0", "00", " ", "false"])])
    return calls


def response():
    r = rng.random()
    if r < 0.6:
        return None
    if r < 0.7:
        return "connection_failure"
    status = rng.choice([400, 401, 404, 408, 409, 429, 500, 502, 503])
    body = rng.choice([
        '{"errors":["user identifier is invalid"],"status":0}',
        '{"errors":["a","b, c"],"status":0}',
        '{"errors":[],"status":0}',
        '{"errors":null}',
        '{"status":0}',
        "Internal Server Error",
        "",
        "[]",
        '{"errors":["déjà"]}',
        '{"errors":[7, 12]}',
    ])
    return {"status": status, "body": body}


def invalid_emergency(calls):
    """Whether the message the calls build has an emergency priority without retry or expire."""
    priority = retry = expire = None
    for c in calls:
        if c[0] == "priority":
            priority, retry, expire = c[1], (c[2] if len(c) > 2 else None), (c[3] if len(c) > 3 else None)
        elif c[0] == "emergencyPriority":
            priority, retry, expire = 2, c[1], c[2]
        elif c[0].endswith("Priority"):
            priority, retry, expire = None, None, None
    return priority == 2 and (retry is None or expire is None)


def wrong_length(route):
    return isinstance(route, str) and route not in ("", "0") and len(route.encode()) != 30


cases = []
for i in range(count):
    calls, to = message(), route()
    while invalid_emergency(calls) and wrong_length(to):
        to = route()
    case = {"name": f"fuzz_{i:04d}", "about": "random", "message": calls, "route": to}
    res = response()
    if res is not None:
        case["response"] = res
    cases.append(case)

with open(f"{worktree}/compat/cases.json", "w", encoding="utf-8", newline="\n") as f:
    json.dump(cases, f, ensure_ascii=False, indent=1)
print(f"wrote {count} cases with seed {seed}")
