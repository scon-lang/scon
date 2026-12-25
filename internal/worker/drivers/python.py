"""Run only the rule emitted into this private directory."""
import os
import sys

sys.path.insert(0, os.path.dirname(__file__))
import rule

for x in range(rule.INPUT_MIN, rule.INPUT_MAX + 1):
    decision = rule.evaluate(x)
    output = "" if decision.output is None else str(decision.output)
    sys.stdout.write(f"{x}\t{decision.status}\t{output}\t{decision.failed_check or ''}\n")
