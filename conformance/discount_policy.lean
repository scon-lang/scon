-- Hand-written policy test. Append to the generated discount model before checking.

namespace Merchant
def approvedNet (cents : Int) : Int :=
  if cents ≤ 9999 then cents else (9 * cents + 9) / 10

theorem discount_policy (x : Int) (_lo : 0 ≤ x) (_hi : x ≤ 1000000) :
    SCON.admitted x ∧ SCON.evaluate x = approvedNet x := by
  simp [SCON.admitted, SCON.evaluate, SCON.discountFloor, approvedNet] at *
  repeat' first | trivial | split at * | omega
#print axioms discount_policy
end Merchant
