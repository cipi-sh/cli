package cmd

import (
	"time"

	"github.com/briandowns/spinner"
	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
)

// spinnerReporter is how cipi-cli shows async jobs: the id once dispatched,
// a spinner while it waits. pkg/api itself prints nothing, so programs that
// embed it (Cipi Desktop) are not written to.
type spinnerReporter struct{}

func (spinnerReporter) JobDispatched(jobID string) {
	output.Info("Job dispatched: %s", jobID)
}

func (spinnerReporter) WaitStarted(string) func() {
	s := spinner.New(spinner.CharSets[14], 120*time.Millisecond)
	s.Suffix = "  Processing..."
	s.Color("cyan")
	s.Start()
	return s.Stop
}

func init() {
	api.DefaultReporter = spinnerReporter{}
}
