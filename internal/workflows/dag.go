package workflows

import (
	"fmt"
)

type StepDef struct {
	Key            string   `json:"key"`
	Name           string   `json:"name"`
	JobType        string   `json:"job_type"`
	DependsOn      []string `json:"depends_on,omitempty"`
	MaxAttempts    int      `json:"max_attempts,omitempty"`
	TimeoutSeconds int      `json:"timeout_seconds,omitempty"`
}

type Definition struct {
	Steps []StepDef `json:"steps"`
}

func Validate(def Definition) error {
	if len(def.Steps) == 0 {
		return fmt.Errorf("workflow must have at least one step")
	}
	seen := map[string]bool{}
	for _, s := range def.Steps {
		if s.Key == "" {
			return fmt.Errorf("step key is required")
		}
		if s.JobType == "" {
			return fmt.Errorf("step %s: job_type is required", s.Key)
		}
		if seen[s.Key] {
			return fmt.Errorf("duplicate step key: %s", s.Key)
		}
		seen[s.Key] = true
	}
	for _, s := range def.Steps {
		for _, dep := range s.DependsOn {
			if dep == s.Key {
				return fmt.Errorf("step %s depends on itself", s.Key)
			}
			if !seen[dep] {
				return fmt.Errorf("step %s depends on unknown step %s", s.Key, dep)
			}
		}
	}
	// cycle detection (Kahn)
	indeg := map[string]int{}
	edges := map[string][]string{}
	for _, s := range def.Steps {
		indeg[s.Key] = 0
	}
	for _, s := range def.Steps {
		for _, dep := range s.DependsOn {
			edges[dep] = append(edges[dep], s.Key)
			indeg[s.Key]++
		}
	}
	q := []string{}
	for k, v := range indeg {
		if v == 0 {
			q = append(q, k)
		}
	}
	visited := 0
	for len(q) > 0 {
		n := q[0]
		q = q[1:]
		visited++
		for _, m := range edges[n] {
			indeg[m]--
			if indeg[m] == 0 {
				q = append(q, m)
			}
		}
	}
	if visited != len(def.Steps) {
		return fmt.Errorf("workflow contains a cycle")
	}
	return nil
}

func Roots(def Definition) []string {
	var roots []string
	for _, s := range def.Steps {
		if len(s.DependsOn) == 0 {
			roots = append(roots, s.Key)
		}
	}
	return roots
}
