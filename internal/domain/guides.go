package domain

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

type GuideMethod struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Runtime     string   `json:"runtime,omitempty"`
	Checklist   []string `json:"checklist,omitempty"`
	RunSteps    []string `json:"run_steps,omitempty"`
	KnownIssues string   `json:"known_issues,omitempty"`
}
type Guide struct {
	Role       string        `json:"role,omitempty"`
	MethodName string        `json:"method_name,omitempty"`
	RunSteps   []string      `json:"run_steps,omitempty"`
	Methods    []GuideMethod `json:"methods,omitempty"`
}

type Progress struct {
	MethodID string `json:"method_id"`
	Revision string `json:"guide_revision"`
	Done     []bool `json:"done"`
}

func (d Distribution) Method(id string) (GuideMethod, bool) {
	if id == "" || id == "default" {
		name := d.MethodName
		if name == "" {
			name = "Default method"
		}
		return GuideMethod{ID: "default", Name: name, Runtime: d.Runtime, Checklist: d.Checklist, RunSteps: d.RunSteps, KnownIssues: d.KnownIssues}, true
	}
	for _, m := range d.Methods {
		if m.ID == id {
			return m, true
		}
	}
	return GuideMethod{}, false
}

// Text and order determine which checks still apply. Editing a note or
// scanning a file never resets progress.
func (m GuideMethod) Revision() string {
	data, _ := json.Marshal([][]string{m.Checklist, m.RunSteps})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func (d Distribution) Revision() string {
	main, _ := d.Method("default")
	ids := map[string]string{main.ID: main.Revision()}
	for _, m := range d.Methods {
		ids[m.ID] = m.Revision()
	}
	data, _ := json.Marshal(ids)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

var methodID = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")

func steps(lines []string) []string {
	var clean []string
	for _, line := range lines {
		if text := strings.TrimSpace(line); text != "" {
			clean = append(clean, text)
		}
	}
	return clean
}
func (d *Distribution) validateGuide() error {
	if d.Role == "" {
		d.Role = "base"
	}
	switch d.Role {
	case "base", "expansion", "patch", "mod":
	default:
		return fmt.Errorf("%w: unknown release role", ErrInvalid)
	}
	d.MethodName = CleanTitle(d.MethodName)
	d.Checklist = steps(d.Checklist)
	d.RunSteps = steps(d.RunSteps)
	d.ChecklistDone = nil
	d.Progress = nil
	d.GuideRevision = ""
	if len(d.Methods) > 20 || len(d.Checklist)+len(d.RunSteps) > 300 {
		return fmt.Errorf("%w: guide too large", ErrInvalid)
	}
	seen := map[string]bool{"default": true}
	for i := range d.Methods {
		m := &d.Methods[i]
		m.Name = CleanTitle(m.Name)
		m.Checklist = steps(m.Checklist)
		m.RunSteps = steps(m.RunSteps)
		if seen[m.ID] || !methodID.MatchString(m.ID) || m.Name == "" || len(m.Checklist)+len(m.RunSteps) > 300 {
			return fmt.Errorf("%w: every method needs a unique ID, a name and at most 300 steps", ErrInvalid)
		}
		seen[m.ID] = true
	}
	return nil
}

func HasPlayable(results []string) bool {
	best := BestStatus(results)
	return best == ResultPlayable || best == ResultVerified
}

func Compatibility(results []string) string {
	state := ResultUntested
	for _, result := range results {
		if result == ResultUntested {
			continue
		}
		if state != ResultUntested && result != state {
			return "mixed"
		}
		state = result
	}
	return state
}
