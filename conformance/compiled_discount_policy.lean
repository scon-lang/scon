-- Independent policy test for the compiled discount. Append to the translation bundle.

namespace Merchant
open SCON
def approvedNet (cents : Int) : Int :=
  if cents ≤ 9999 then cents else (9 * cents + 9) / 10

theorem compiled_discount_policy (x : Int) (_lo : 0 ≤ x) (_hi : x ≤ 1000000) :
    irDecision candidate x = some (.ok (approvedNet x)) := by
  rw [decision_equivalent]
  have view : sourceView original x = (approvedNet x, [
      ("requires.nonnegative_subtotal", true),
      ("ensures.net_nonnegative", true),
      ("ensures.no_increase", true),
      ("ensures.threshold_price", true),
      ("ensures.when_discount_applies", true),
      ("invariants.currency_preserved", true)]) := by
    by_cases h : 10000 ≤ x
    · have arithmetic :
          x - x * 10 / 100 = (9 * x + 9) / 10 ∧
          0 ≤ x ∧ 0 ≤ x - x * 10 / 100 ∧ x - x * 10 / 100 ≤ x ∧
          (x ≠ 10000 ∨ x - x * 10 / 100 = 9000) ∧ x ≠ x - x * 10 / 100 := by omega
      simpa [sourceView, original, eval, approvedNet, h, show ¬x ≤ 9999 by omega] using arithmetic
    · have arithmetic : 0 ≤ x ∧ (x ≠ 10000 ∨ x = 9000) := by omega
      simpa [sourceView, original, eval, approvedNet, h, show x ≤ 9999 by omega] using arithmetic
  unfold sourceDecision
  rw [view]
  simp [decidePrice, original, show ¬(x < 0 ∨ 1000000 < x) by omega]
  <;> rfl
#print axioms compiled_discount_policy
end Merchant
