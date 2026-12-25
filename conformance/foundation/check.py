"""Independent fixture calculations for SIP 0002. No native syntax reader."""
import itertools
import json
from collections import deque
from pathlib import Path

HERE = Path(__file__).resolve().parent
BITS = (False, True)


def unique(pairs):
    obj = dict(pairs)
    if len(obj) != len(pairs):
        raise ValueError("duplicate JSON key")
    return obj


def check(name, actual, expected):
    # Unlike Python equality, JSON distinguishes false from zero.
    if json.dumps(actual, sort_keys=True) != json.dumps(expected, sort_keys=True):
        raise ValueError(f"{name}: calculated {actual!r}, expected {expected!r}")


def model(feature, state, args):
    def reject(key):
        return ["Excluded", key, state]

    def violation(key):
        return ["Violates", key, state]

    result, post = "Unit", {}
    if feature in ("Counter.inc", "Counter.unguarded"):
        n = state["n"]
        if feature == "Counter.inc" and n >= 2:
            return reject("requires.room")
        post = {"n": n + 1}
        if post["n"] > 2:
            return violation("range.n")
    elif feature in ("Transfer.move", "Transfer.shortCredit"):
        m = args["m"]
        if not 1 <= m <= 10:
            return ["OutOfDomain", "m", state]
        if state["a"] < m:
            return reject("requires.funds")
        post = {"a": state["a"] - m, "b": state["b"] + m}
        if feature == "Transfer.shortCredit":
            post["b"] -= 1
        if post["b"] - state["b"] != m:
            return violation("ensures.credit")
        if post["a"] + post["b"] != 10:
            return violation("invariant.total")
    elif feature in ("Risk.approve", "Risk.cap11"):
        cap = 11 if feature == "Risk.cap11" else 10
        result = args["lots"] <= cap - args["held"]
        if result and args["held"] + args["lots"] > 10:
            return violation("ensures.cap")
    elif feature in ("Access.read", "Access.either"):
        result = (any if feature == "Access.either" else all)([args["auth"], args["owner"]])
        if result and not (args["auth"] and args["owner"]):
            return violation("ensures.private")
    elif feature in ("Door.enter", "Door.close"):
        opening = feature == "Door.enter"
        if opening == state["open"]:
            return reject("requires.closed" if opening else "requires.opened")
        post = {"open": opening}
    elif feature in ("Robot.move", "Robot.ignoreClear"):
        if not args["fresh"]:
            return reject("assume.sample")
        result = args["request"] and (feature == "Robot.ignoreClear" or args["clear"])
        if result and not args["clear"]:
            return violation("ensures.interlock")
    elif feature in ("Entry.tick", "Entry.rewind"):
        event = args["e"]
        if event["now"] < state["last"]:
            return reject("assume.sample")
        post = {"mode": "Closed" if event["unlock"] else state["mode"],
                "last": 0 if feature == "Entry.rewind" else event["now"]}
        if (post["mode"] == "Locked") != (state["mode"] == "Locked" and not event["unlock"]):
            return violation("ensures.locked")
        if post["last"] < state["last"]:
            return violation("step.ordered")
    else:
        raise ValueError(feature)
    return ["Ok", result, post]


def explore(initial, requests):
    queue = deque([initial])
    seen = set()
    accepted = excluded = 0
    while queue:
        state = queue.popleft()
        key = tuple(sorted(state.items()))
        if key in seen:
            continue
        seen.add(key)
        for feature, args in requests:
            status, value, post = model(feature, state, args)
            if status == "Excluded":
                excluded += 1
            elif status == "Ok":
                accepted += 1
                queue.append(post)
            else:
                raise ValueError((feature, state, args, status, value))
    return [len(seen), accepted + excluded, accepted, excluded]


def exploration():
    return {
        "Counter": explore({"n": 0}, [("Counter.inc", {})]),
        "Transfer": explore({"a": 10, "b": 0}, [
            ("Transfer.move", {"m": m}) for m in range(1, 11)]),
        "Risk": explore({}, [
            ("Risk.approve", {"held": h, "lots": n})
            for h in range(11) for n in range(1, 11)]),
        "Access": explore({}, [
            ("Access.read", {"auth": a, "owner": b})
            for a, b in itertools.product(BITS, repeat=2)]),
        "Door": explore({"open": False}, [("Door.enter", {}), ("Door.close", {})]),
        "Robot": explore({}, [
            ("Robot.move", {"fresh": a, "clear": b, "request": c})
            for a, b, c in itertools.product(BITS, repeat=3)]),
    }


def observe(feature, state, args, observed):
    if "result" not in observed or "post" not in observed:
        return "Incomplete"
    y, t = observed["result"], observed["post"]
    if feature == "Router.choose":
        if state != {} or t != {} or y not in ("East", "West"):
            raise ValueError("invalid router fixture")
        if y == "West" and not args["westReady"]:
            return "Violates:ensures.available"
    elif feature == "Scheduler.grant":
        if not state["active"] or state["pending"] <= 0:
            return "Excluded:requires.work"
        if not 0 <= t["pending"] <= 10:
            return "Violates:range.pending"
        if not 1 <= y <= 10:
            return "Violates:range.result"
        if t["active"] != state["active"]:
            return "Violates:frame.active"
        if state["pending"] - t["pending"] != y:
            return "Violates:ensures.accounted"
    else:
        raise ValueError(feature)
    return "Conforms"


def replay(steps):
    if not steps:
        return ["Incomplete", 0, [], 0]
    count, excluded, previous = 0, [], None
    for index, (observed, before, amount, response, after) in enumerate(steps):
        if observed != index or before is None:
            return ["Incomplete", count, excluded, index]
        if previous is not None and previous != before:
            return ["Violates:binding.continuity", count, excluded, index]
        a, b = before
        denied = amount > a
        if denied:
            excluded.append(index)
        if after is None or response is None:
            return ["Incomplete", count, excluded, index]
        if response != ("Excluded:requires.funds" if denied else "Ok"):
            return ["Violates:binding.response", count, excluded, index]
        if denied:
            if before != after:
                return ["Violates:binding.stasis", count, excluded, index]
        else:
            if after != [a - amount, b + amount]:
                field = "a" if after[0] != a - amount else "b"
                return ["Violates:model." + field, count, excluded, index]
            count += 1
        previous = after
    status = "Conforms" if count else "Excluded"
    return [status, count, excluded, None]


def valid(kind, data):
    if kind == "enum":
        declared, members, actual, case = data
        return declared == actual and case in members
    if kind in ("record", "frame"):
        fields, *groups = data
        return sorted(fields) == sorted(itertools.chain.from_iterable(groups))
    raise ValueError(kind)


def main():
    data = json.loads((HERE / "vectors.json").read_bytes(), object_pairs_hook=unique)
    check("suite", data["suite"], "sip-0002/phase-1")
    check("exploration", exploration(), data["exploration"])
    sizes = {"models": 24, "observations": 11, "traces": 9, "floor": 6, "static": 10}
    for section, count in sizes.items():
        check(section, len(data[section]), count)
    for row in data["models"]:
        check(row[0], model(*row[:-1]), row[-1])
    for row in data["observations"]:
        check(row[0], observe(*row[:-1]), row[-1])
    for case in data["traces"]:
        check(case["case"], replay(case["steps"]), case["receipt"])
    for x, d, expected in data["floor"]:
        check((x, d), x // d if d > 0 else "Invalid", expected)
    for kind, args, expected in data["static"]:
        check(kind, "Valid" if valid(kind, args) else "Invalid", expected)
    print(f"SIP 0002: six explorations and {sum(sizes.values())} fixture checks passed")


if __name__ == "__main__":
    main()
