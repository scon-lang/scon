import Std

-- scon-lean4/1 · example.merchant/shipping_fee @ 2
-- Amounts are exact signed integers in units of the declared scale.
namespace SCON

def contractSHA256 : String := "1958551a4047f1702dc6ec514d2bfa81a42d04ed5d12bc93c173a6001e49829b"

def discountFloor (amount rate base : Int) : Int :=
  amount - (amount * rate) / base

-- input: Money, scale 2
def inputCurrency : String := "HKD"
-- output: Money, scale 2
def outputCurrency : String := "HKD"

def evaluate (x : Int) : Int :=
  (if (x ≥ (5000 : Int)) then (0 : Int) else (500 : Int))

def admitted (x : Int) : Prop :=
  (0 ≤ x ∧ x ≤ 1000000)

theorem domain_witness : admitted 4999 := by
  unfold admitted
  decide
#print axioms domain_witness

theorem domain_output_range (x : Int) (_h : admitted x) : (0 ≤ evaluate x ∧ evaluate x ≤ 500) := by
  simp [admitted, evaluate, discountFloor, inputCurrency, outputCurrency] at *
  repeat' first | trivial | split at * | omega
#print axioms domain_output_range

theorem ensures_free_from_fifty (x : Int) (_h : admitted x) : (if (x ≥ (5000 : Int)) then ((evaluate x) = (0 : Int)) else ((evaluate x) = (500 : Int))) := by
  simp [admitted, evaluate, discountFloor, inputCurrency, outputCurrency] at *
  repeat' first | trivial | split at * | omega
#print axioms ensures_free_from_fifty

theorem invariants_currency_preserved (x : Int) (_h : admitted x) : (inputCurrency = outputCurrency) := by
  simp [admitted, evaluate, discountFloor, inputCurrency, outputCurrency] at *
  repeat' first | trivial | split at * | omega
#print axioms invariants_currency_preserved

end SCON
