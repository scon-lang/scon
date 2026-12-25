import Std

-- scon-lean4/1 · example.merchant/fixed_discount @ 1
-- Amounts are exact signed integers in units of the declared scale.
namespace SCON

def contractSHA256 : String := "1fbb2381e72aa12c2c107daf98d95774c435165bf7cf42e74128edb9b558a822"

def discountFloor (amount rate base : Int) : Int :=
  amount - (amount * rate) / base

-- input: Money, scale 2
def inputCurrency : String := "HKD"
-- output: Money, scale 2
def outputCurrency : String := "HKD"

def evaluate (x : Int) : Int :=
  (if (x ≥ (10000 : Int)) then (discountFloor x 10 100) else x)

-- requires.nonnegative_subtotal: (x ≥ (0 : Int))
def admitted (x : Int) : Prop :=
  (0 ≤ x ∧ x ≤ 1000000) ∧
  (x ≥ (0 : Int))

theorem domain_witness : admitted 9999 := by
  unfold admitted
  decide
#print axioms domain_witness

theorem domain_output_range (x : Int) (_h : admitted x) : (0 ≤ evaluate x ∧ evaluate x ≤ 1000000) := by
  simp [admitted, evaluate, discountFloor, inputCurrency, outputCurrency] at *
  repeat' first | trivial | split at * | omega
#print axioms domain_output_range

theorem ensures_net_nonnegative (x : Int) (_h : admitted x) : ((evaluate x) ≥ (0 : Int)) := by
  simp [admitted, evaluate, discountFloor, inputCurrency, outputCurrency] at *
  repeat' first | trivial | split at * | omega
#print axioms ensures_net_nonnegative

theorem ensures_no_increase (x : Int) (_h : admitted x) : (x ≥ (evaluate x)) := by
  simp [admitted, evaluate, discountFloor, inputCurrency, outputCurrency] at *
  repeat' first | trivial | split at * | omega
#print axioms ensures_no_increase

theorem ensures_threshold_price (x : Int) (_h : admitted x) : (if (x = (10000 : Int)) then ((evaluate x) = (9000 : Int)) else True) := by
  simp [admitted, evaluate, discountFloor, inputCurrency, outputCurrency] at *
  repeat' first | trivial | split at * | omega
#print axioms ensures_threshold_price

theorem ensures_when_discount_applies (x : Int) (_h : admitted x) : (if (x ≥ (10000 : Int)) then (¬ (x = (evaluate x))) else (x = (evaluate x))) := by
  simp [admitted, evaluate, discountFloor, inputCurrency, outputCurrency] at *
  repeat' first | trivial | split at * | omega
#print axioms ensures_when_discount_applies

theorem invariants_currency_preserved (x : Int) (_h : admitted x) : (inputCurrency = outputCurrency) := by
  simp [admitted, evaluate, discountFloor, inputCurrency, outputCurrency] at *
  repeat' first | trivial | split at * | omega
#print axioms invariants_currency_preserved

end SCON
