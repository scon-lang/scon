package core

import (
	"math/big"
	"slices"
)

// VerifyLimits bounds explicit-state finite exploration. Zero values fall back
// to DefaultVerifyLimits.
type VerifyLimits struct {
	MaxStates   int
	MaxRequests int
}

// DefaultVerifyLimits bounds finite exploration so oversized products report
// Incomplete instead of exhausting memory.
var DefaultVerifyLimits = VerifyLimits{
	MaxStates:   100_000,
	MaxRequests: 1_000_000,
}

// TraceStep records one request in a shortest counterexample prefix.
type TraceStep struct {
	Feature string
	Inputs  map[string]Value
}

// VerifyStatus classifies the outcome of finite reachable verification.
type VerifyStatus string

const (
	admissionsFound   VerifyStatus = "AdmissionsFound"
	VerifyExhaustive  VerifyStatus = "Exhaustive"
	VerifyViolates    VerifyStatus = "Violates"
	VerifyIncomplete  VerifyStatus = "Incomplete"
	VerifyUnsupported VerifyStatus = "Unsupported"
)

// VerifyReport summarizes the exact counts, witnesses, exclusions and any
// first violation found by finite breadth-first exploration.
type VerifyReport struct {
	Status            VerifyStatus
	Reason            string
	ReachableStates   int
	RequestsVisited   int
	Admitted          int
	Excluded          int
	FeatureWitnesses  map[string]int
	UncoveredFeatures []string
	FailurePhase      string
	FailureTarget     string
	Counterexample    []TraceStep
}

// Verify performs deterministic breadth-first reachable safety checking for
// reference-model systems according to VERIFICATION_MODEL.md.
func (s *System) Verify(limits VerifyLimits) VerifyReport {
	return s.explore(limits, false)
}

// In admissionsOnly mode stop once every feature has a reachable witness.
// Only Verify can report an exhaustive safety result to callers.
func (s *System) explore(limits VerifyLimits, admissionsOnly bool) VerifyReport {
	if limits.MaxStates <= 0 {
		limits.MaxStates = DefaultVerifyLimits.MaxStates
	}
	if limits.MaxRequests <= 0 {
		limits.MaxRequests = DefaultVerifyLimits.MaxRequests
	}

	witnesses := make(map[string]int, len(s.Features))
	for _, f := range s.Features {
		witnesses[f.Name] = 0
		if f.Relation {
			return VerifyReport{
				Status:           VerifyUnsupported,
				Reason:           "behavioral relation feature " + f.Name + " requires all-successor exploration",
				FeatureWitnesses: witnesses,
			}
		}
	}

	initRes := s.Init()
	if !initRes.OK {
		return VerifyReport{
			Status:           VerifyViolates,
			Reason:           "initialization violation",
			FeatureWitnesses: witnesses,
			FailurePhase:     initRes.Phase,
			FailureTarget:    initRes.Target,
		}
	}

	// Share prefixes between successors. Copying the full path on each
	// transition makes even a deterministic counter quadratic in depth.
	type path struct {
		previous *path
		step     TraceStep
	}
	type queueItem struct {
		state  State
		prefix *path
	}

	initKey := s.StateKey(initRes.State)
	visited := map[string]bool{initKey: true}
	queue := []queueItem{{state: initRes.State}}

	report := VerifyReport{
		ReachableStates:  1,
		FeatureWitnesses: witnesses,
	}

	remaining := len(s.Features)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		for _, feat := range s.Features {
			stopEarly := false
			errIncomplete := false

			s.enumerateInputs(feat.Inputs, func(in map[string]Value) bool {
				if report.RequestsVisited >= limits.MaxRequests {
					errIncomplete = true
					return false
				}
				report.RequestsVisited++

				out := s.Step(feat.Name, cur.state, in)
				switch out.Status {
				case StatusExcluded:
					report.Excluded++
				case StatusOK:
					if witnesses[feat.Name] == 0 {
						remaining--
					}
					report.Admitted++
					report.FeatureWitnesses[feat.Name]++
					if admissionsOnly && remaining == 0 {
						report.Status = admissionsFound
						stopEarly = true
						return false
					}
					nextKey := s.StateKey(out.Successor)
					if !visited[nextKey] {
						if len(visited) >= limits.MaxStates {
							errIncomplete = true
							return false
						}
						visited[nextKey] = true
						report.ReachableStates++
						var nextPrefix *path
						if !admissionsOnly {
							nextPrefix = &path{cur.prefix, TraceStep{Feature: feat.Name, Inputs: cloneInputs(in)}}
						}
						queue = append(queue, queueItem{state: out.Successor, prefix: nextPrefix})
					}
				case StatusViolates:
					report.Admitted++
					report.FeatureWitnesses[feat.Name]++
					failPrefix := []TraceStep{{Feature: feat.Name, Inputs: cloneInputs(in)}}
					for p := cur.prefix; p != nil; p = p.previous {
						failPrefix = append(failPrefix, p.step)
					}
					slices.Reverse(failPrefix)
					report.Status = VerifyViolates
					report.FailurePhase = out.Phase
					report.FailureTarget = out.Target
					report.Counterexample = failPrefix
					report.Reason = "reachable guarantee violation"
					stopEarly = true
					return false
				default:
					errIncomplete = true
					return false
				}
				return true
			})

			if stopEarly {
				return report
			}
			if errIncomplete {
				report.Status = VerifyIncomplete
				report.Reason = "exploration budget exceeded"
				return report
			}
		}
	}

	for _, f := range s.Features {
		if report.FeatureWitnesses[f.Name] == 0 {
			report.UncoveredFeatures = append(report.UncoveredFeatures, f.Name)
		}
	}
	if len(report.UncoveredFeatures) > 0 {
		report.Status = VerifyIncomplete
		report.Reason = "one or more features have zero reachable admissions"
		return report
	}

	report.Status = VerifyExhaustive
	return report
}

func cloneInputs(in map[string]Value) map[string]Value {
	cp := make(map[string]Value, len(in))
	for k, v := range in {
		cp[k] = v
	}
	return cp
}

// enumerateInputs invokes fn for every tuple in the Cartesian product of fields
// in ascending parameter name order with the last parameter varying fastest.
func (s *System) enumerateInputs(fields []Field, fn func(map[string]Value) bool) {
	cur := make(map[string]Value, len(fields))
	var walk func(idx int) bool
	walk = func(idx int) bool {
		if idx == len(fields) {
			return fn(cur)
		}
		f := fields[idx]
		return s.enumerateDomain(f.Domain, func(v Value) bool {
			cur[f.Name] = v
			return walk(idx + 1)
		})
	}
	walk(0)
}

func (s *System) enumerateDomain(dom Domain, fn func(Value) bool) bool {
	switch dom.Kind {
	case "boolean":
		if !fn(BoolValue(false)) {
			return false
		}
		return fn(BoolValue(true))
	case "interval":
		one := big.NewInt(1)
		for x := new(big.Int).Set(dom.Lo); x.Cmp(dom.Hi) <= 0; x.Add(x, one) {
			if !fn(BigIntValue(x)) {
				return false
			}
		}
		return true
	case "named":
		if _, isEnum := s.enums[dom.Name]; isEnum {
			for _, td := range s.Types {
				if td.Kind == "enum" && td.Name == dom.Name {
					for _, c := range td.Cases {
						if !fn(EnumValue(dom.Name, c)) {
							return false
						}
					}
					return true
				}
			}
		}
		if rec, isRec := s.records[dom.Name]; isRec {
			fields := make(map[string]Value, len(rec.Fields))
			var walk func(idx int) bool
			walk = func(idx int) bool {
				if idx == len(rec.Fields) {
					return fn(RecordValue(dom.Name, fields))
				}
				rf := rec.Fields[idx]
				return s.enumerateDomain(rf.Domain, func(v Value) bool {
					fields[rf.Name] = v
					return walk(idx + 1)
				})
			}
			return walk(0)
		}
	}
	return false
}
