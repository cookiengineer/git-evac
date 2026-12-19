package structs

import (
	"context"
	"git-evac-app/actions"
	"git-evac/schemas"
	"sync"
)

type Action struct {
	Type       string              `json:"type"`
	Owner      string              `json:"owner"`
	Repository string              `json:"repository"`
	Response   *schemas.Repository `json:"response"`
	Error      error               `json:"error"`
}

type Scheduler struct {
	Queue   []Action
	Results chan Action

	mutex      *sync.Mutex
	cancelfunc context.CancelFunc
	done       chan struct{}
}

func NewScheduler() *Scheduler {
	return &Scheduler{
		Queue:   make([]Action, 0),
		Results: make(chan Action, 0),
		mutex:   &sync.Mutex{},
	}
}

func (scheduler *Scheduler) Add(typ string, owner string, repository string) bool {

	scheduler.mutex.Lock()
	defer scheduler.mutex.Unlock()

	for _, action := range scheduler.Queue {
		if action.Type == typ && action.Owner == owner && action.Repository == repository {
			return false
		}
	}

	scheduler.Queue = append(scheduler.Queue, Action{
		Type:       typ,
		Owner:      owner,
		Repository: repository,
	})

	return true

}

func (scheduler *Scheduler) Reset() {

	scheduler.mutex.Lock()
	if scheduler.cancelfunc != nil {
		scheduler.cancelfunc()
		scheduler.cancelfunc = nil
	}
	done := scheduler.done
	scheduler.mutex.Unlock()

	if done != nil {
		<-done
	}

	scheduler.mutex.Lock()
	scheduler.Queue = make([]Action, 0)
	scheduler.Results = make(chan Action, 0)
	scheduler.done = nil
	scheduler.mutex.Unlock()

}

func (scheduler *Scheduler) Start() {

	scheduler.mutex.Lock()

	batch := make([]Action, len(scheduler.Queue))
	copy(batch, scheduler.Queue)
	scheduler.Queue = make([]Action, 0)

	ctx, cancel := context.WithCancel(context.Background())
	scheduler.cancelfunc = cancel
	scheduler.Results = make(chan Action, len(batch))
	results := scheduler.Results
	done := make(chan struct{})
	scheduler.done = done

	scheduler.mutex.Unlock()

	go func() {

		defer func() {
			scheduler.mutex.Lock()
			scheduler.cancelfunc = nil
			scheduler.mutex.Unlock()
			cancel()
			close(results)
			close(done)
		}()

		for _, action := range batch {

			select {
			case <-ctx.Done():
				return
			default:
			}

			var response *schemas.Repository = nil
			var err error = nil

			switch action.Type {
			case "clone":
				response, err = actions.Clone(action.Owner, action.Repository)
			case "fix":
				response, err = actions.Fix(action.Owner, action.Repository)
			case "commit":
				response, err = actions.Commit(action.Owner, action.Repository)
			case "pull":
				response, err = actions.Pull(action.Owner, action.Repository)
			case "push":
				response, err = actions.Push(action.Owner, action.Repository)
			case "backup":
				response, err = actions.Backup(action.Owner, action.Repository)
			case "restore":
				response, err = actions.Restore(action.Owner, action.Repository)
			case "fixremotes":
				response, err = actions.FixRemotes(action.Owner, action.Repository)
			case "fixidentity":
				response, err = actions.FixIdentity(action.Owner, action.Repository)
			}

			action.Response = response
			action.Error = err

			select {
			case <-ctx.Done():
				return
			case results <- action:
			}

		}

	}()

}

func (scheduler *Scheduler) Stop() {

	scheduler.mutex.Lock()
	if scheduler.cancelfunc != nil {
		scheduler.cancelfunc()
		scheduler.cancelfunc = nil
	}
	scheduler.mutex.Unlock()

}

func (scheduler *Scheduler) Wait() {

	scheduler.mutex.Lock()
	done := scheduler.done
	scheduler.mutex.Unlock()

	if done != nil {
		<-done
	}

}
