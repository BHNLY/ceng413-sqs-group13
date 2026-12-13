package tracker

import "testing"

func TestDeriveTestStatus(t *testing.T) {
	cases := []struct {
		name  string
		steps []Result
		want  TestStatus
	}{
		{"no steps", nil, TestNotRun},
		{"all passed", []Result{Passed, Passed}, TestPassed},
		{"one failed", []Result{Passed, Failed, NotRun}, TestFailed},
		{"some not run", []Result{Passed, NotRun}, TestNotRun},
		{"none run", []Result{NotRun, NotRun}, TestNotRun},
	}
	for _, c := range cases {
		if got := DeriveTestStatus(c.steps); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestDeriveReqStatus(t *testing.T) {
	cases := []struct {
		name  string
		tests []TestStatus
		want  ReqStatus
	}{
		{"no tests", nil, ReqWaiting},
		{"all passed", []TestStatus{TestPassed, TestPassed}, ReqVerified},
		{"one failed", []TestStatus{TestPassed, TestFailed, TestNotRun}, ReqFailed},
		{"some not run", []TestStatus{TestPassed, TestNotRun}, ReqWaiting},
	}
	for _, c := range cases {
		if got := DeriveReqStatus(c.tests); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}
