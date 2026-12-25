import { once } from "node:events";
import { evaluate, INPUT_MIN, INPUT_MAX } from "./rule.mts";

let batch = "";
for (let x = INPUT_MIN; x <= INPUT_MAX; x++) {
  const d = evaluate(x);
  batch += `${x}\t${d.status}\t${d.output ?? ""}\t${d.failedCheck ?? ""}\n`;
  if (batch.length >= 65536) {
    if (!process.stdout.write(batch)) await once(process.stdout, "drain");
    batch = "";
  }
}
if (batch) process.stdout.write(batch);
