import Std

/- SIP 0002. A mathematical model of already elaborated steps.
   Products encode complete records, and X can include a feature tag.
   Names, binding, domain definitions and the ordering of named clauses
   are supplied by the elaborator. No parser or runtime is assumed. -/
namespace Foundation

-- A typed core of total expressions. Reads stand for resolved projections.
-- Every coordinate in a product reads the same immutable environment.
inductive Term (E : Type) : Type → Type 1 where
  | lit {A} (a : A) : Term E A
  | read {A} (field : E → A) : Term E A
  | pair {A B} (a : Term E A) (b : Term E B) : Term E (A × B)
  | add (a b : Term E Int) : Term E Int
  | sub (a b : Term E Int) : Term E Int
  | scale (k : Int) (a : Term E Int) : Term E Int
  | floorDiv (a : Term E Int) (d : Nat) (positive : 0 < d) : Term E Int
  | le (a b : Term E Int) : Term E Bool
  | branch {A} (p : Term E Bool) (a b : Term E A) : Term E A

def eval {E A : Type} (e : E) : Term E A → A
  | .lit a => a
  | .read field => field e
  | .pair a b => (eval e a, eval e b)
  | .add a b => eval e a + eval e b
  | .sub a b => eval e a - eval e b
  | .scale k a => k * eval e a
  | .floorDiv a d _ => eval e a / (d : Int)
  | .le a b => decide (eval e a ≤ eval e b)
  | .branch p a b => if eval e p then eval e a else eval e b

variable {S X Y : Type}

structure Model (S X Y : Type) where
  result : Term (S × X) Y
  next : Term (S × X) S

def Candidate (m : Model S X Y) (s : S) (x : X) (p : Y × S) : Prop :=
  eval (s,x) m.result = p.1 ∧ eval (s,x) m.next = p.2

theorem candidate_unique (m : Model S X Y) (s : S) (x : X) :
    ∃ p, Candidate m s x p ∧ ∀ q, Candidate m s x q → q = p := by
  refine ⟨(eval (s,x) m.result, eval (s,x) m.next), ⟨rfl, rfl⟩, ?_⟩
  intro q h
  exact Prod.ext h.1.symm h.2.symm

inductive Fault where
  | assumption (name : String)
  | requirement (name : String)
  | range | frame | model
  | ensures (name : String)
  | step | invariant
  deriving DecidableEq, Repr

abbrev Tests := List (Fault × Bool)

-- Ordered evidence, including the first failure. None means acceptance.
inductive Judges : Tests → Option Fault → Prop where
  | done : Judges [] none
  | stop {f rest} : Judges ((f,false) :: rest) (some f)
  | pass {f rest v} : Judges rest v → Judges ((f,true) :: rest) v

def first : Tests → Option Fault
  | [] => none
  | (f,false) :: _ => some f
  | (_,true) :: rest => first rest

theorem judge_iff (ts : Tests) (v : Option Fault) : Judges ts v ↔ first ts = v := by
  constructor
  · intro h
    induction h with
    | done => rfl
    | stop => rfl
    | pass _ ih => exact ih
  · intro h
    subst v
    induction ts with
    | nil => exact .done
    | cons head rest ih =>
      rcases head with ⟨f, _ | _⟩
      · exact .stop
      · exact .pass ih

theorem pass_append (a b : Tests) :
    first (a ++ b) = none ↔ first a = none ∧ first b = none := by
  induction a with
  | nil => simp [first]
  | cons head rest ih =>
    rcases head with ⟨f, _ | _⟩
    · simp [first]
    · exact ih

structure Contract (S X Y : Type) where
  init : S → Prop
  admission : S → X → Tests  -- assumptions followed by caller requirements
  fits : S → X → Y × S → Bool
  frame : S → S → Bool
  ensures : S → X → Y × S → Tests
  step : S → S → Bool
  inv : S → Bool

def guarantees (c : Contract S X Y) (s : S) (x : X) (p : Y × S) : Tests :=
  [(.range, c.fits s x p), (.frame, c.frame s p.2)] ++
  (c.ensures s x p ++ [(.step, c.step s p.2), (.invariant, c.inv p.2)])

-- A relation supplies no choice function. Reference observations must
-- additionally agree with the model, after range and frame checks.
def observe [DecidableEq Y] [DecidableEq S] (c : Contract S X Y)
    (m : Option (Model S X Y)) (s : S) (x : X) (p : Y × S) : Tests :=
  let agreement : Tests := match m with
    | none => []
    | some r => [(.model, decide (p = (eval (s,x) r.result, eval (s,x) r.next)))]
  c.admission s x ++ [(.range, c.fits s x p), (.frame, c.frame s p.2)] ++
    agreement ++ c.ensures s x p ++ [(.step, c.step s p.2), (.invariant, c.inv p.2)]

theorem observation_deterministic [DecidableEq Y] [DecidableEq S]
    (c : Contract S X Y) (m : Option (Model S X Y)) (s : S) (x : X)
    (p : Y × S) {v w : Option Fault}
    (a : Judges (observe c m s x p) v) (b : Judges (observe c m s x p) w) :
    v = w := by
  exact ((judge_iff _ _).mp a).symm.trans ((judge_iff _ _).mp b)

theorem observation_preserves [DecidableEq Y] [DecidableEq S]
    (c : Contract S X Y) (m : Option (Model S X Y)) (s : S) (x : X)
    (p : Y × S) (h : Judges (observe c m s x p) none) :
    c.step s p.2 = true ∧ c.inv p.2 = true := by
  have ok := (judge_iff _ _).mp h
  unfold observe at ok
  have last := ((pass_append _ _).mp ok).2
  cases hs : c.step s p.2 <;> cases hv : c.inv p.2 <;> simp_all [first]

-- A raw candidate is a mathematical value, never an output on failure.
def Runs (c : Contract S X Y) (m : Model S X Y) (s : S) (x : X)
    (p : Y × S) (v : Option Fault) : Prop :=
  Candidate m s x p ∧ Judges (c.admission s x ++ guarantees c s x p) v

theorem model_total (c : Contract S X Y) (m : Model S X Y) (s : S) (x : X) :
    ∃ p v, Runs c m s x p v := by
  obtain ⟨p, hp, _⟩ := candidate_unique m s x
  exact ⟨p, _, hp, (judge_iff _ _).mpr rfl⟩

theorem model_deterministic (c : Contract S X Y) (m : Model S X Y)
    {s x p q v w} (a : Runs c m s x p v) (b : Runs c m s x q w) :
    p = q ∧ v = w := by
  obtain ⟨r, _, unique⟩ := candidate_unique m s x
  have h := (unique p a.1).trans (unique q b.1).symm
  subst q
  exact ⟨rfl, ((judge_iff _ _).mp a.2).symm.trans ((judge_iff _ _).mp b.2)⟩

theorem preserves (c : Contract S X Y) (m : Model S X Y)
    {s x p} (h : Runs c m s x p none) :
    c.step s p.2 = true ∧ c.inv p.2 = true := by
  have ok := (judge_iff _ _).mp h.2
  rw [pass_append, guarantees, pass_append, pass_append] at ok
  have last := ok.2.2.2
  cases hs : c.step s p.2 <;> cases hv : c.inv p.2 <;> simp_all [first]

inductive Reach (c : Contract S X Y) (m : Model S X Y) : S → Prop where
  | start {s} : c.init s → Reach c m s
  | advance {s x p} : Reach c m s → Runs c m s x p none → Reach c m p.2

def SafeAt (c : Contract S X Y) (m : Model S X Y) (s : S) : Prop :=
  ∀ x p, first (c.admission s x) = none → Candidate m s x p →
    first (guarantees c s x p) = none

-- Closure alone is insufficient. Require safety for every raw admitted attempt.
theorem induction_sound (c : Contract S X Y) (m : Model S X Y) (J : S → Prop)
    (base : ∀ s, c.init s → J s)
    (valid : ∀ s, J s → c.inv s = true)
    (raw : ∀ s, J s → ∀ x p, first (c.admission s x) = none →
      Candidate m s x p → first (guarantees c s x p) = none ∧ J p.2)
    {s} (h : Reach c m s) : J s ∧ c.inv s = true ∧ SafeAt c m s := by
  have j : J s := by
    induction h with
    | start hi => exact base _ hi
    | advance _ run ih =>
      have a := (pass_append _ _).mp ((judge_iff _ _).mp run.2)
      exact (raw _ ih _ _ a.1 run.1).2
  exact ⟨j, valid s j, fun x p a r => (raw s j x p a r).1⟩

namespace Control

def counter : Contract Int Unit Unit where
  init n := n = 0
  admission _ _ := []
  fits _ _ p := decide (0 ≤ p.2 ∧ p.2 ≤ 2)
  frame _ _ := true
  ensures _ _ _ := []
  step _ _ := true
  inv n := decide (0 ≤ n ∧ n ≤ 2)

def jump (atState : Int) : Model Int Unit Unit where
  result := .lit ()
  next := .branch (.le (.lit atState) (.read Prod.fst)) (.lit 3) (.read Prod.fst)

theorem reachable_safe {n} (h : Reach counter (jump 2) n) :
    n = 0 ∧ SafeAt counter (jump 2) n := by
  have aux := induction_sound counter (jump 2) (fun i => i = 0)
    (fun _ hi => hi) (by intro i hi; subst i; decide)
    (by
      intro i hi x p _ cand
      cases x
      subst i
      have e : p = ((), (0 : Int)) := Prod.ext cand.1.symm cand.2.symm
      subst p
      exact ⟨by decide, rfl⟩) h
  exact ⟨aux.1, aux.2.2⟩

theorem unreachable_bad : counter.inv 2 = true ∧ ¬ SafeAt counter (jump 2) 2 ∧
    ¬ Reach counter (jump 2) 2 := by
  refine ⟨by decide, ?_, fun h => absurd (reachable_safe h).1 (by decide)⟩
  intro safe
  have bad := safe () ((),3) rfl ⟨rfl,rfl⟩
  exact absurd bad (by decide)

theorem reachable_bad : Reach counter (jump 0) 0 ∧ ¬ SafeAt counter (jump 0) 0 := by
  refine ⟨.start rfl, ?_⟩
  intro safe
  have bad := safe () ((),3) rfl ⟨rfl,rfl⟩
  exact absurd bad (by decide)

end Control

#print axioms candidate_unique
#print axioms judge_iff
#print axioms pass_append
#print axioms observation_deterministic
#print axioms observation_preserves
#print axioms model_total
#print axioms model_deterministic
#print axioms preserves
#print axioms induction_sound
#print axioms Control.reachable_safe
#print axioms Control.unreachable_bad
#print axioms Control.reachable_bad

end Foundation
