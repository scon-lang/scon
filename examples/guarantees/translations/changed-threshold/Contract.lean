import Lean

/- SCON scalar core. The reference expressions and stack instructions have
   different semantics. The compiler theorem relates them before any concrete
   document is read. All numeric values are exact integer coefficients. -/
namespace SCON
open Lean (ToExpr Json)

inductive Kind where
  | num | flag
deriving ToExpr

abbrev Value : Kind → Type
  | .num => Int
  | .flag => Bool

inductive Source : Kind → Type where
  | input : Source .num
  | output : Source .num
  | amount : Int → Source .num
  | boolean : Bool → Source .flag
  | add : Source .num → Source .num → Source .num
  | sub : Source .num → Source .num → Source .num
  | discount : Source .num → Int → Nat → Source .num
  | ge : Source .num → Source .num → Source .flag
  | equals : Source .num → Source .num → Source .flag
  | iff : Source .flag → Source .flag → Source .flag
  | sameCurrency : String → String → Source .flag
  | both : Source .flag → Source .flag → Source .flag
  | neg : Source .flag → Source .flag
  | choose : Source .flag → Source k → Source k → Source k
deriving ToExpr

def eval (x y : Int) : {k : Kind} → Source k → Value k
  | _, .input => x
  | _, .output => y
  | _, .amount n => n
  | _, .boolean b => b
  | _, .add a b => (eval x y a : Int) + eval x y b
  | _, .sub a b => (eval x y a : Int) - eval x y b
  | _, .discount a r s =>
    let price : Int := eval x y a
    price - price * r / 10^s
  | _, .ge a b => decide ((eval x y a : Int) ≥ eval x y b)
  | _, .equals a b => (eval x y a : Int) == eval x y b
  | _, .iff a b => (eval x y a : Bool) == eval x y b
  | _, .sameCurrency a b => a == b
  | _, .both a b => (eval x y a : Bool) && eval x y b
  | _, .neg a => !(eval x y a : Bool)
  | _, .choose p a b => if (eval x y p : Bool) then eval x y a else eval x y b

inductive Cell where
  | num : Int → Cell
  | flag : Bool → Cell

def pack : (k : Kind) → Value k → Cell
  | .num => .num
  | .flag => .flag

inductive Op where
  | load | result | push (n : Int) | flag (b : Bool)
  | dup | add | sub | mul | div | ge | eqNum | eqBool | both | neg | select
deriving ToExpr, DecidableEq

abbrev Stack := List Cell
def step (x y : Int) : Op → Stack → Option Stack
  | .load, s => some (.num x :: s)
  | .result, s => some (.num y :: s)
  | .push n, s => some (.num n :: s)
  | .flag b, s => some (.flag b :: s)
  | .dup, a :: s => some (a :: a :: s)
  | .add, .num b :: .num a :: s => some (.num (a + b) :: s)
  | .sub, .num b :: .num a :: s => some (.num (a - b) :: s)
  | .mul, .num b :: .num a :: s => some (.num (a * b) :: s)
  | .div, .num b :: .num a :: s => some (.num (a / b) :: s)
  | .ge, .num b :: .num a :: s => some (.flag (decide (b ≤ a)) :: s)
  | .eqNum, .num b :: .num a :: s => some (.flag (a == b) :: s)
  | .eqBool, .flag b :: .flag a :: s => some (.flag (a == b) :: s)
  | .both, .flag b :: .flag a :: s => some (.flag (a && b) :: s)
  | .neg, .flag a :: s => some (.flag (!a) :: s)
  | .select, b :: a :: .flag p :: s => some ((if p then a else b) :: s)
  | _, _ => none

def run (x y : Int) : List Op → Stack → Option Stack
  | [], s => some s
  | op :: ops, s => (step x y op s).bind (run x y ops)

def compile : {k : Kind} → Source k → List Op
  | _, .input => [.load]
  | _, .output => [.result]
  | _, .amount n => [.push n]
  | _, .boolean b => [.flag b]
  | _, .add a b => compile a ++ compile b ++ [.add]
  | _, .sub a b => compile a ++ compile b ++ [.sub]
  | _, .discount a r s => compile a ++ [.dup, .push r, .mul, .push (10^s), .div, .sub]
  | _, .ge a b => compile a ++ compile b ++ [.ge]
  | _, .equals a b => compile a ++ compile b ++ [.eqNum]
  | _, .iff a b => compile a ++ compile b ++ [.eqBool]
  | _, .sameCurrency a b => [.flag (a == b)]
  | _, .both a b => compile a ++ compile b ++ [.both]
  | _, .neg a => compile a ++ [.neg]
  | _, .choose p a b => compile p ++ compile a ++ compile b ++ [.select]

-- Strong induction hypothesis: compiled expressions preserve an arbitrary
-- stack underneath the result and continue with any remaining instructions.
theorem compile_correct (x y : Int) (e : Source k) (tail : List Op) (s : Stack) :
    run x y (compile e ++ tail) s = run x y tail (pack k (eval x y e) :: s) := by
  induction e generalizing tail s <;>
    simp [compile, eval, List.append_assoc, *, run, step, pack]
  split <;> simp_all
#print axioms compile_correct

structure Port where
  kind : String
  currency : String
  scale : String
  lo : Int
  hi : Int
deriving ToExpr, DecidableEq

structure Rule where
  input : Port
  output : Port
  body : Source .num
  checks : List (String × Source .flag)
deriving ToExpr

structure Image where
  input : Port
  output : Port
  body : List Op
  checks : List (String × List Op)
deriving ToExpr, DecidableEq

def lower (r : Rule) : Image :=
  ⟨r.input, r.output, compile r.body, r.checks.map (fun (name,p) => (name, compile p))⟩

def sourceView (r : Rule) (x : Int) : Int × List (String × Bool) :=
  let y : Int := eval x 0 r.body
  (y, r.checks.map (fun (name,p) => (name, eval x y p)))

def runCheck (x y : Int) (entry : String × List Op) : Option (String × Bool) :=
  match run x y entry.2 [] with
  | some [.flag b] => some (entry.1,b)
  | _ => none

def stackView (ir : Image) (x : Int) : Option (Int × List (String × Bool)) :=
  match run x 0 ir.body [] with
  | some [.num y] => (ir.checks.mapM (runCheck x y)).map (fun bs => (y,bs))
  | _ => none

theorem run_one (x y : Int) (e : Source k) :
    run x y (compile e) [] = some [pack k (eval x y e)] := by
  simpa [run] using compile_correct x y e [] []

theorem check_all (x y : Int) (cs : List (String × Source .flag)) :
    (cs.map (fun (name,p) => (name, compile p))).mapM (runCheck x y) =
    some (cs.map (fun (name,p) => (name, eval x y p))) := by
  induction cs with
  | nil => rfl
  | cons head rest ih =>
    rcases head with ⟨name,p⟩
    simp [List.mapM_cons, runCheck, run_one, pack, ih]

theorem rule_correct (r : Rule) (x : Int) :
    stackView (lower r) x = some (sourceView r x) := by
  simp [stackView, lower, run_one, pack, sourceView, check_all]
#print axioms rule_correct

/- The following readers execute at elaboration time, outside the theorem.
   Only fixed constructors and data are reified. No contract text is parsed
   as Lean code. The Go loader validates the closed schemas and numeric types. -/
private def field (j : Json) (key : String) : Except String String :=
  j.getObjValAs? String key

private def number (s : String) : Except String Int := do
  let some n := s.toNat? | throw "expected unsigned digits"
  return Int.ofNat n

private def fixed (s : String) : Except String (Int × Nat) := do
  match s.splitOn "." with
  | [whole] => return (← number whole,0)
  | [whole,frac] => return (← number (whole ++ frac),frac.length)
  | _ => throw "invalid fixed point value"

private def port (j : Json) : Except String Port := do
  let kind ← field j "type"
  let tag ← if kind == "Money" then field j "currency" else pure ""
  let scale ← if kind == "Integer" then pure "0" else field j "scale"
  let (lo,_) ← fixed (← field j "min")
  let (hi,_) ← fixed (← field j "max")
  return ⟨kind,tag,scale,lo,hi⟩

private inductive Term where
  | n (e : Source .num) (tag : String)
  | b (e : Source .flag)

inductive Decision where
  | outside
  | rejected (firstFailedCheck : String)
  | ok (price : Int)
deriving DecidableEq

-- This subset is pure and total. Select the first failed check, so an IR
-- body value cannot become a payment if the contract should reject it.
def decidePrice (portIn : Port) (x : Int) (view : Int × List (String × Bool)) : Decision :=
  if x < portIn.lo ∨ portIn.hi < x then .outside
  else match view.2.find? (fun p => !p.2) with
       | some (name,_) => .rejected name
       | none => .ok view.1

def sourceDecision (r : Rule) (x : Int) : Decision :=
  decidePrice r.input x (sourceView r x)

def irDecision (ir : Image) (x : Int) : Option Decision :=
  (stackView ir x).map (decidePrice ir.input x)

theorem decision_correct (r : Rule) (x : Int) :
    irDecision (lower r) x = some (sourceDecision r x) := by
  unfold irDecision
  rw [rule_correct]
  rfl
#print axioms decision_correct

private def readTerm (i o : String) : Nat → Json → Except String Term
  | 0, _ => throw "expression depth"
  | fuel+1, j => do
    let read := readTerm i o fuel
    match j with
    | .str "input" => return .n .input i
    | .str "output" => return .n .output o
    | .bool b => return .b (.boolean b)
    | _ =>
      match (← j.getArr?).toList with
      | [.str "integer",.str s] | [.str "decimal",.str s] =>
        return .n (.amount (← fixed s).1) ""
      | [.str "money",.str tag,.str s] => return .n (.amount (← fixed s).1) tag
      | [.str "discount_floor",a,r] =>
        let .n p tag ← read a | throw "discount on flag"
        let [.str "decimal",.str s] := (← r.getArr?).toList | throw "rate must be literal"
        let (n,k) ← fixed s
        return .n (.discount p n k) tag
      | [.str "if",p,a,b] =>
        let .b cond ← read p | throw "non-boolean condition"
        match ← read a, ← read b with
        | .n l t, .n r u =>
          if t != u then throw "branch currency mismatch"
          return .n (.choose cond l r) t
        | .b l, .b r => return .b (.choose cond l r)
        | _,_ => throw "incompatible branches"
      | [.str "not",a] =>
        let .b p ← read a | throw "non-boolean negation"
        return .b (.neg p)
      | [.str op,a,b] =>
        match op, ← read a, ← read b with
        | "add", .n l t, .n r _ => return .n (.add l r) t
        | "sub", .n l t, .n r _ => return .n (.sub l r) t
        | "ge", .n l _, .n r _ => return .b (.ge l r)
        | "eq", .n l _, .n r _ => return .b (.equals l r)
        | "same_currency", .n _ t, .n _ u => return .b (.sameCurrency t u)
        | "eq", .b l, .b r => return .b (.iff l r)
        | "and", .b l, .b r => return .b (.both l r)
        | _,_,_ => throw "unknown or ill-typed binary operation"
      | _ => throw "unsupported SCON expression"

private def readRule (j : Json) : Except String Rule := do
  let i ← port (← j.getObjVal? "input")
  let o ← port (← j.getObjVal? "output")
  let read := readTerm i.currency o.currency 65
  let .n body tag ← read (← j.getObjVal? "expression") | throw "numeric body required"
  if tag != o.currency then throw "result currency mismatch"
  let gs ← j.getObjVal? "guarantees"
  let mut checks := #[]
  for phase in ["requires","ensures","invariants"] do
    let props ← (← gs.getObjVal? phase).getObj?
    checks ← props.foldM (fun acc name raw => do
      let .b pred ← read raw | throw "non-boolean guarantee"
      return acc.push (phase ++ "." ++ name,pred)) checks
  return ⟨i,o,body,checks.toList⟩

private def readCode (j : Json) : Except String (List Op) := do
  (← j.getArr?).toList.mapM fun raw => do
    match (← raw.getStr?).splitOn ":" with
    | ["input"] => return .load
    | ["output"] => return .result
    | ["push",n] => return .push (← number n)
    | ["true"] => return .flag true
    | ["false"] => return .flag false
    | ["dup"] => return .dup
    | ["add"] => return .add
    | ["sub"] => return .sub
    | ["mul"] => return .mul
    | ["div"] => return .div
    | ["ge"] => return .ge
    | ["eq_num"] => return .eqNum
    | ["eq_bool"] => return .eqBool
    | ["and"] => return .both
    | ["not"] => return .neg
    | ["select"] => return .select
    | _ => throw "unknown IR instruction"

private def readImage (j : Json) : Except String Image := do
  let i ← port (← j.getObjVal? "input")
  let o ← port (← j.getObjVal? "output")
  let body ← readCode (← j.getObjVal? "body")
  let checks ← (← (← j.getObjVal? "checks").getArr?).toList.mapM fun entry => do
    return (← field entry "id", ← readCode (← entry.getObjVal? "code"))
  return ⟨i,o,body,checks⟩

elab "scon_rule% " s:str : term => do
  match Json.parse s.getString >>= readRule with
  | .ok r => return Lean.toExpr r
  | .error err => throwError "SCON: {err}"

elab "stack_ir% " s:str : term => do
  match Json.parse s.getString >>= readImage with
  | .ok ir => return Lean.toExpr ir
  | .error err => throwError "IR: {err}"

end SCON

namespace SCON
-- SCON SHA-256: 1fbb2381e72aa12c2c107daf98d95774c435165bf7cf42e74128edb9b558a822
-- IR SHA-256: ea10afd0522c00c78402dbde119d89c53461bb5e7952494c466f89f25336908d
def original : Rule := scon_rule% "{\n  \"specification\": \"scon/draft-3\",\n  \"profile\": \"typed-pricing/1\",\n  \"rule\": \"example.merchant/fixed_discount\",\n  \"revision\": \"1\",\n  \"description\": \"Subtract 10% at HKD 100.00 and above, rounding the discount down to a whole cent.\",\n  \"imports\": {},\n  \"input\": {\"type\": \"Money\", \"currency\": \"HKD\", \"scale\": \"2\", \"min\": \"0.00\", \"max\": \"10000.00\"},\n  \"output\": {\"type\": \"Money\", \"currency\": \"HKD\", \"scale\": \"2\", \"min\": \"0.00\", \"max\": \"10000.00\"},\n  \"guarantees\": {\n    \"requires\": {\n      \"nonnegative_subtotal\": [\"ge\", \"input\", [\"money\", \"HKD\", \"0.00\"]]\n    },\n    \"ensures\": {\n      \"net_nonnegative\": [\"ge\", \"output\", [\"money\", \"HKD\", \"0.00\"]],\n      \"no_increase\": [\"ge\", \"input\", \"output\"],\n      \"threshold_price\": [\"if\", [\"eq\", \"input\", [\"money\", \"HKD\", \"100.00\"]], [\"eq\", \"output\", [\"money\", \"HKD\", \"90.00\"]], true],\n      \"when_discount_applies\": [\"if\", [\"ge\", \"input\", [\"money\", \"HKD\", \"100.00\"]], [\"not\", [\"eq\", \"input\", \"output\"]], [\"eq\", \"input\", \"output\"]]\n    },\n    \"invariants\": {\n      \"currency_preserved\": [\"same_currency\", \"input\", \"output\"]\n    }\n  },\n  \"expression\": [\"if\", [\"ge\", \"input\", [\"money\", \"HKD\", \"100.00\"]],\n    [\"discount_floor\", \"input\", [\"decimal\", \"0.10\"]], \"input\"\n  ],\n  \"examples\": [\n    {\"input\": {\"currency\": \"HKD\", \"amount\": \"99.99\"}, \"expected\": {\"currency\": \"HKD\", \"amount\": \"99.99\"}},\n    {\"input\": {\"currency\": \"HKD\", \"amount\": \"100.01\"}, \"expected\": {\"currency\": \"HKD\", \"amount\": \"90.01\"}}\n  ]\n}\n"
def candidate : Image := stack_ir% "{\n  \"format\": \"scon-stack/1\",\n  \"contract_sha256\": \"1fbb2381e72aa12c2c107daf98d95774c435165bf7cf42e74128edb9b558a822\",\n  \"input\": {\n    \"type\": \"Money\",\n    \"currency\": \"HKD\",\n    \"scale\": \"2\",\n    \"min\": \"0.00\",\n    \"max\": \"10000.00\"\n  },\n  \"output\": {\n    \"type\": \"Money\",\n    \"currency\": \"HKD\",\n    \"scale\": \"2\",\n    \"min\": \"0.00\",\n    \"max\": \"10000.00\"\n  },\n  \"body\": [\n    \"input\",\n    \"push:10001\",\n    \"ge\",\n    \"input\",\n    \"dup\",\n    \"push:10\",\n    \"mul\",\n    \"push:100\",\n    \"div\",\n    \"sub\",\n    \"input\",\n    \"select\"\n  ],\n  \"checks\": [\n    {\n      \"id\": \"requires.nonnegative_subtotal\",\n      \"code\": [\n        \"input\",\n        \"push:0\",\n        \"ge\"\n      ]\n    },\n    {\n      \"id\": \"ensures.net_nonnegative\",\n      \"code\": [\n        \"output\",\n        \"push:0\",\n        \"ge\"\n      ]\n    },\n    {\n      \"id\": \"ensures.no_increase\",\n      \"code\": [\n        \"input\",\n        \"output\",\n        \"ge\"\n      ]\n    },\n    {\n      \"id\": \"ensures.threshold_price\",\n      \"code\": [\n        \"input\",\n        \"push:10000\",\n        \"eq_num\",\n        \"output\",\n        \"push:9000\",\n        \"eq_num\",\n        \"true\",\n        \"select\"\n      ]\n    },\n    {\n      \"id\": \"ensures.when_discount_applies\",\n      \"code\": [\n        \"input\",\n        \"push:10000\",\n        \"ge\",\n        \"input\",\n        \"output\",\n        \"eq_num\",\n        \"not\",\n        \"input\",\n        \"output\",\n        \"eq_num\",\n        \"select\"\n      ]\n    },\n    {\n      \"id\": \"invariants.currency_preserved\",\n      \"code\": [\n        \"true\"\n      ]\n    }\n  ]\n}\n"

theorem artifact_differs : candidate ≠ lower original := by
  decide
#print axioms artifact_differs

theorem observed_results : (sourceView original 10000).1 = (9000 : Int) ∧
    (stackView candidate 10000).map Prod.fst = some (10000 : Int) := by
  decide
#print axioms observed_results

theorem different_decisions : sourceDecision original 10000 = .ok (9000 : Int) ∧
    irDecision candidate 10000 = some (.rejected "ensures.threshold_price") ∧
    irDecision candidate 10000 ≠ some (sourceDecision original 10000) := by
  decide
#print axioms different_decisions

end SCON
