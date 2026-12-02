package engine

import (
	"fmt"

	"github.com/updatecli/releasepost/internal/core/result"
)

/*
Run executes the engine.
It will run all the runners and save the changelogs to disk.

A failing changelog doesn't stop the others: Run returns an error
listing the failed changelogs once every changelog was processed.
*/
func (e *Engine) Run(cleanRun bool) error {

	for i := range e.jobs {
		e.jobs[i].err = e.runJob(e.jobs[i])
	}

	if err := e.Clean(cleanRun); err != nil {
		fmt.Printf("unable to clean changelog: %v\n", err.Error())
	}

	fmt.Println(e.result)

	return e.failures()
}

/*
runJob retrieves the changelogs of a job and saves them to disk.
*/
func (e *Engine) runJob(j job) error {
	// The runner couldn't be created, Init already reported why.
	if j.err != nil {
		return j.err
	}

	changelogs, err := j.runner.Run()
	if err != nil {
		fmt.Printf("unable to run runner: %v\n", err.Error())
		return fmt.Errorf("unable to run runner: %w", err)
	}

	if len(changelogs) == 0 {
		fmt.Printf("no changelog found for %s\n", j.label())
		return nil
	}

	err = j.config.SaveToDisk(changelogs)
	if err != nil {
		fmt.Printf("unable to save changelog to disk: %v\n", err.Error())
		return fmt.Errorf("unable to save changelog to disk: %w", err)
	}

	// Files may have been written even when some index files failed,
	// so the result is always updated to keep the clean mode from removing them.
	indexErr := j.config.SaveIndexToDisk(changelogs)
	if indexErr != nil {
		fmt.Printf("unable to save changelog index to disk: %v\n", indexErr.Error())
		indexErr = fmt.Errorf("unable to save changelog index to disk: %w", indexErr)
	}

	err = result.ChangelogResult.UpdateResult(&e.result)
	if err != nil {
		fmt.Printf("unable to update result: %v\n", err.Error())
		return fmt.Errorf("unable to update result: %w", err)
	}

	return indexErr
}

/*
failures prints the failed changelogs and returns an error if there is any.
*/
func (e *Engine) failures() error {
	failed := 0
	for _, j := range e.jobs {
		if j.err == nil {
			continue
		}
		if failed == 0 {
			fmt.Printf("\nFailed changelogs:\n")
		}
		failed++
		fmt.Printf("\t* %s: %v\n", j.label(), j.err)
	}

	if failed > 0 {
		return fmt.Errorf("%d of %d changelogs failed", failed, len(e.jobs))
	}
	return nil
}
