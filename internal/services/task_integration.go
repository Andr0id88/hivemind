package services

import (
	"context"
	"errors"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

func (s *TaskService) Integration(id string) (tasks.IntegrationView, error) {
	command, err := s.store.RequiredCommand(id)
	if err != nil {
		return tasks.IntegrationView{}, err
	}
	return s.store.Integration(id, command)
}
func (s *TaskService) RecoverIntegration(id string) error { return s.store.RecoverIntegration(id) }
func (s *TaskService) RunIntegrationChecks(id string) error {
	if _, err := s.store.Get(id); err != nil {
		return err
	}
	command, err := s.store.RequiredCommand(id)
	if err != nil {
		return err
	}
	key := "integration:" + id
	taskCheckRuns.Lock()
	if taskCheckRuns.runs[key] != nil {
		taskCheckRuns.Unlock()
		return errors.New("integration retest already running")
	}
	ctx, cancel := context.WithCancel(context.Background())
	taskCheckRuns.runs[key] = cancel
	taskCheckRuns.Unlock()
	defer func() { cancel(); taskCheckRuns.Lock(); delete(taskCheckRuns.runs, key); taskCheckRuns.Unlock() }()
	_, err = s.store.RunIntegrationCheck(ctx, id, command)
	return err
}
func (s *TaskService) CancelIntegrationChecks(id string) error {
	taskCheckRuns.Lock()
	cancel := taskCheckRuns.runs["integration:"+id]
	taskCheckRuns.Unlock()
	if cancel == nil {
		return errors.New("no integration retest is running in this app")
	}
	cancel()
	return nil
}
