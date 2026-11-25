package main

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// Herdr is the slice of the herdr CLI this hook uses.
type Herdr interface {
	// Name returns the pane's current agent name, "" when it has none.
	Name(pane string) (string, error)
	// Rename gives the pane's agent a name; errNameTaken when another agent has it.
	Rename(pane, name string) error
}

var errNameTaken = errors.New("agent_name_taken")

type cliHerdr struct{ bin string }

func (h cliHerdr) cmd(args ...string) ([]byte, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, h.bin, args...)
	var stderr strings.Builder
	c.Stderr = &stderr
	out, err := c.Output()
	return out, []byte(stderr.String()), err
}

func (h cliHerdr) Name(pane string) (string, error) {
	out, _, err := h.cmd("agent", "get", pane)
	if err != nil {
		return "", err
	}
	var r struct {
		Result struct {
			Agent struct {
				Name string `json:"name"`
			} `json:"agent"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return "", err
	}
	return r.Result.Agent.Name, nil
}

func (h cliHerdr) Rename(pane, name string) error {
	_, stderr, err := h.cmd("agent", "rename", pane, name)
	if err == nil {
		return nil
	}
	var r struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(stderr, &r) == nil && r.Error.Code == "agent_name_taken" {
		return errNameTaken
	}
	return err
}
