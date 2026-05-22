package policy

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Rule maps a set of subjects (users/groups) and tools to an allow/deny decision
// and optionally requires human approval before execution.
type Rule struct {
	Name            string   `yaml:"name"`
	Subjects        []string `yaml:"subjects"`        // "user:alice", "group:ops", "*"
	Tools           []string `yaml:"tools"`           // tool names or "*"
	Allow           bool     `yaml:"allow"`
	RequireApproval bool     `yaml:"require_approval"`
	Approvers       []string `yaml:"approvers,omitempty"` // who can approve
}

type policyFile struct {
	Policies []Rule `yaml:"policies"`
}

// Engine evaluates RBAC decisions.
type Engine struct {
	rules []Rule
}

// Decision is the outcome of a policy evaluation.
type Decision struct {
	Allow           bool
	RequireApproval bool
	Approvers       []string
	MatchedRule     string
}

func Load(path string) (*Engine, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read policy file: %w", err)
	}
	var pf policyFile
	if err := yaml.Unmarshal(data, &pf); err != nil {
		return nil, fmt.Errorf("parse policy: %w", err)
	}
	return &Engine{rules: pf.Policies}, nil
}

// NewEngine builds an engine directly from rules (useful in tests).
func NewEngine(rules []Rule) *Engine {
	return &Engine{rules: rules}
}

// Evaluate finds the first matching rule for (callerID, callerGroup, tool)
// and returns the decision. Later rules take precedence (last-match wins)
// to mirror how most RBAC systems handle deny-overrides.
func (e *Engine) Evaluate(callerID, callerGroup, tool string) Decision {
	var matched *Rule
	for i := range e.rules {
		r := &e.rules[i]
		if subjectMatches(r.Subjects, callerID, callerGroup) && toolMatches(r.Tools, tool) {
			matched = r
		}
	}
	if matched == nil {
		// default deny
		return Decision{Allow: false, MatchedRule: "<default-deny>"}
	}
	return Decision{
		Allow:           matched.Allow,
		RequireApproval: matched.RequireApproval,
		Approvers:       matched.Approvers,
		MatchedRule:     matched.Name,
	}
}

func subjectMatches(subjects []string, userID, group string) bool {
	for _, s := range subjects {
		if s == "*" {
			return true
		}
		if s == "user:"+userID {
			return true
		}
		if strings.HasPrefix(s, "group:") && s == "group:"+group {
			return true
		}
	}
	return false
}

func toolMatches(tools []string, tool string) bool {
	for _, t := range tools {
		if t == "*" || t == tool {
			return true
		}
	}
	return false
}
