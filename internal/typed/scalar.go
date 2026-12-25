package typed

import (
	"errors"
	"iter"
	"strconv"
)

// ScalarDecision represents a call in exact integer coefficients. Output is
// absent on failure, including when an observed price violated a postcondition.
type ScalarDecision struct {
	Status      string `json:"status"`
	Output      string `json:"output_coefficient,omitempty"`
	FailedCheck string `json:"failed_check,omitempty"`
}

// ScalarCases walks a numeric rule in coefficient order using the same domain,
// work budget and evaluator as Verify. Keep going past failed checks so a
// translation test can distinguish faithfully reproduced failures from drift.
func (c *Contract) ScalarCases() (int64, iter.Seq2[int64, ScalarDecision], error) {
	if c == nil || c.summary.Specification != GuaranteedSpecification || c.summary.Contracts != 1 ||
		!c.input.numeric() || !c.output.numeric() {
		return 0, nil, errors.New("expected a standalone numeric Draft 3 rule")
	}
	plan, err := c.input.domain()
	if err != nil {
		return 0, nil, err
	}
	if plan.size > maxWork/int64(c.cost) {
		return 0, nil, errors.New("expanded expression budget exceeded")
	}
	return plan.size, func(yield func(int64, ScalarDecision) bool) {
		log := &execution{}
		for i := int64(0); i < plan.size; i++ {
			x := plan.at(i).(int64)
			log.checks = log.checks[:0]
			log.failure = nil
			value := c.invoke(x, log)
			d := ScalarDecision{Status: "OK"}
			if f := log.failure; f != nil {
				d.Status = "GUARANTEE_VIOLATION"
				if c.excluded(f) {
					d.Status = "PRECONDITION_FAILED"
				}
				d.FailedCheck = f.Property.Phase + "." + f.Property.Name
			} else {
				d.Output = strconv.FormatInt(value.(int64), 10)
			}
			if !yield(x, d) {
				return
			}
		}
	}, nil
}
