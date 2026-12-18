// Package sdk bridges the product's pinned repository handles to an isolated Agents SDK worker.
package sdk

import (
	"context"
	"errors"

	"codeatlas/internal/raa"
	"codeatlas/internal/resource"
	"codeatlas/internal/semantic"
)

type Analyzer interface {
	Analyze(context.Context, resource.Repo, Task, func(Event)) (Report, error)
}
type Client struct {
	Python, Worker              string
	MaxTools, MaxBytes, Seconds int
	MaxCost                     float64
	TextOnly                    bool
}
type Task struct {
	Graph       *semantic.Index   `json:"-"`
	Question    string            `json:"question"`
	Context     string            `json:"context,omitempty"`
	Hints       []string          `json:"hints,omitempty"`
	Inputs      map[string]string `json:"inputs,omitempty"`
	Allow, Deny []string          `json:"-"`
	MaxCost     float64           `json:"-"`
	BaseCommit  string            `json:"-"`
}
type Finding struct {
	Text string   `json:"text"`
	Refs []string `json:"refs"`
}
type Receipt struct {
	File  string `json:"file"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Hash  string `json:"hash"`
}
type Event struct {
	Stage  string   `json:"stage"`
	Action string   `json:"action"`
	Status string   `json:"status"`
	Calls  int      `json:"calls"`
	Bytes  int      `json:"bytes"`
	Turns  int      `json:"turns"`
	Tokens int      `json:"tokens"`
	Cost   *float64 `json:"cost"`
}
type Usage struct {
	Input     int `json:"input"`
	Cached    int `json:"cached"`
	Write     int `json:"write"`
	Output    int `json:"output"`
	Reasoning int `json:"reasoning"`
}
type Report struct {
	Findings          []Finding          `json:"findings"`
	ExternalCalls     []Finding          `json:"externalCalls"`
	ConfigurationRefs []Finding          `json:"configurationRefs"`
	DiscoveredTargets []string           `json:"discoveredTargets"`
	UnresolvedItems   []string           `json:"unresolvedItems"`
	Sources           map[string]Receipt `json:"sources"`
	Calls             int                `json:"calls"`
	Bytes             int                `json:"bytes"`
	Turns             int                `json:"turns"`
	Tokens            int                `json:"tokens"`
	Cost              *float64           `json:"cost"`
	Events            []Event            `json:"events"`
	Usage             []Usage            `json:"usage"`
	Observations      []raa.Event        `json:"observations"`
}

var (
	ErrBudget   = errors.New("SDK budget exhausted")
	ErrProvider = errors.New("SDK provider unavailable")
	ErrInvalid  = errors.New("invalid SDK answer")
)

func Code(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, resource.ErrDenied):
		return "denied"
	case errors.Is(err, resource.ErrVersion):
		return "version"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, ErrBudget):
		return "budget"
	case errors.Is(err, ErrInvalid):
		return "invalid_output"
	case errors.Is(err, ErrProvider):
		return "provider"
	default:
		return "unavailable"
	}
}
