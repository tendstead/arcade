package domain

import "testing"

func TestGuideRevisionAndSharedEdits(t *testing.T) {
	d := Distribution{Label: "Disc", Kind: KindImage, RelPath: "game.iso", Checklist: []string{" Copy ", "Copy"}, ChecklistDone: []bool{true}, Progress: map[string][]bool{"default": {true}}, Guide: Guide{Methods: []GuideMethod{{ID: "dos", Name: "DOSBox", RunSteps: []string{"Run"}}}}}
	if err := ValidateDistribution(&d); err != nil {
		t.Fatal(err)
	}
	if d.Progress != nil || d.ChecklistDone != nil || len(d.Checklist) != 2 || d.Checklist[0] != "Copy" {
		t.Fatal("shared edits must preserve ordered steps without personal data")
	}
	rev := d.Revision()
	d.KnownIssues = "Run in a window"
	if rev != d.Revision() {
		t.Fatal("unrelated edits invalidated progress")
	}
	d.Methods[0].RunSteps[0] = "Start"
	if rev == d.Revision() {
		t.Fatal("changed steps reused revision")
	}
	d.Methods[0].ID = "default"
	if ValidateDistribution(&d) == nil {
		t.Fatal("reserved method ID accepted")
	}
}
