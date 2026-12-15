package server

import (
	"fmt"
	"unicode/utf8"

	"github.com/BHNLY/ceng413-sqs-group13/internal/tracker"
)

// Text limits, counted in characters. The web page uses the same numbers in its
// maxlength attributes, so a normal user never sees the server error.
const (
	maxName        = 120  // project, epic and sprint names
	maxTitle       = 160  // requirement and test titles
	maxLongText    = 2000 // requirement description and acceptance criteria
	maxStepText    = 300  // one test step action or expected result
	maxStepsInTest = 50
)

// errTooLong is a 400 error that tells the user what was wrong.
var errTooLong = fmt.Errorf("%w: text is too long", tracker.ErrInvalid)

// tooLong reports whether any text is longer than max characters.
func tooLong(max int, texts ...string) bool {
	for _, s := range texts {
		if utf8.RuneCountInString(s) > max {
			return true
		}
	}
	return false
}

// checkRequirement validates the text fields of a requirement.
func checkRequirement(r tracker.Requirement) error {
	if tooLong(maxTitle, r.Title) || tooLong(maxLongText, r.Description, r.AcceptanceCriteria) {
		return errTooLong
	}
	return nil
}

// checkTest validates a test title and its steps.
func checkTest(title string, steps []tracker.Step) error {
	if tooLong(maxTitle, title) || len(steps) > maxStepsInTest {
		return errTooLong
	}
	for _, s := range steps {
		if tooLong(maxStepText, s.Action, s.Expected) {
			return errTooLong
		}
	}
	return nil
}
