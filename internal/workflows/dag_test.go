package workflows

import "testing"

func TestValidateDAG(t *testing.T) {
	def := Definition{Steps: []StepDef{
		{Key: "a", Name: "A", JobType: "echo"},
		{Key: "b", Name: "B", JobType: "echo", DependsOn: []string{"a"}},
		{Key: "c", Name: "C", JobType: "echo", DependsOn: []string{"a"}},
		{Key: "d", Name: "D", JobType: "echo", DependsOn: []string{"b", "c"}},
	}}
	if err := Validate(def); err != nil {
		t.Fatal(err)
	}
}

func TestValidateCycle(t *testing.T) {
	def := Definition{Steps: []StepDef{
		{Key: "a", Name: "A", JobType: "echo", DependsOn: []string{"b"}},
		{Key: "b", Name: "B", JobType: "echo", DependsOn: []string{"a"}},
	}}
	if err := Validate(def); err == nil {
		t.Fatal("expected cycle error")
	}
}

func TestValidateMissingDep(t *testing.T) {
	def := Definition{Steps: []StepDef{{Key: "a", Name: "A", JobType: "echo", DependsOn: []string{"nope"}}}}
	if err := Validate(def); err == nil {
		t.Fatal("expected missing dep error")
	}
}
