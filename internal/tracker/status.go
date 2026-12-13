// Package tracker holds the domain model and the status rules of the
// requirements / sprints / tests tracker.
package tracker

// Result of a single test step.
type Result string

const (
	NotRun Result = ""
	Passed Result = "passed"
	Failed Result = "failed"
)

// TestStatus is derived from step results.
type TestStatus string

const (
	TestNotRun TestStatus = "not_run"
	TestPassed TestStatus = "passed"
	TestFailed TestStatus = "failed"
)

// ReqStatus is derived from the statuses of the linked tests.
type ReqStatus string

const (
	ReqWaiting  ReqStatus = "waiting_for_tests"
	ReqVerified ReqStatus = "verified"
	ReqFailed   ReqStatus = "failed"
)

// DeriveTestStatus: any failed step fails the test; all steps passed passes it;
// anything else (including a test without steps) is not run yet.
func DeriveTestStatus(steps []Result) TestStatus {
	if len(steps) == 0 {
		return TestNotRun
	}
	allPassed := true
	for _, r := range steps {
		switch r {
		case Failed:
			return TestFailed
		case Passed:
		default:
			allPassed = false
		}
	}
	if allPassed {
		return TestPassed
	}
	return TestNotRun
}

// DeriveReqStatus: any failed test fails the requirement; all tests passed
// verifies it; otherwise (no tests, or some not run) it is waiting for tests.
func DeriveReqStatus(tests []TestStatus) ReqStatus {
	if len(tests) == 0 {
		return ReqWaiting
	}
	allPassed := true
	for _, t := range tests {
		switch t {
		case TestFailed:
			return ReqFailed
		case TestPassed:
		default:
			allPassed = false
		}
	}
	if allPassed {
		return ReqVerified
	}
	return ReqWaiting
}
