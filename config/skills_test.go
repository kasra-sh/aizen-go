package config

import (
	"testing"
)

func TestSkillsStarAndList(t *testing.T) {
	doc, err := ParseYAML([]byte(`
id: a
name: A
instructions: hi
model:
  provider: mock
  id: m
skills: "*"
`))
	if err != nil {
		t.Fatal(err)
	}
	a := doc.Single
	if !a.SkillsIsAll() {
		t.Fatalf("want SkillsIsAll, Skills=%v", a.Skills)
	}
	if a.SkillNames() != nil {
		t.Fatalf("SkillNames for *: %v", a.SkillNames())
	}

	doc, err = ParseYAML([]byte(`
id: a
name: A
instructions: hi
model:
  provider: mock
  id: m
skills:
  - shell
  - write
`))
	if err != nil {
		t.Fatal(err)
	}
	a = doc.Single
	if a.SkillsIsAll() {
		t.Fatal("list must not be *")
	}
	names := a.SkillNames()
	if len(names) != 2 || names[0] != "shell" || names[1] != "write" {
		t.Fatalf("SkillNames: %v", names)
	}
}

func TestExampleAgentSkills(t *testing.T) {
	doc, err := LoadFile("../examples/agent.yaml")
	if err != nil {
		t.Fatal(err)
	}
	a := doc.Single
	names := a.SkillNames()
	if len(names) != 2 || names[0] != "shell" || names[1] != "write" {
		t.Fatalf("example skills: %v", names)
	}
}
