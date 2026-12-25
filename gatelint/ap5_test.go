package main

import "testing"

func TestAP5(t *testing.T) {
	checkLint(t, newAP5(fixtureConfig()), map[string]string{
		"internal/app/vocab.go": `package app

import "example.com/m/internal/domain"

const read = "read"

func vocab(a domain.Action) domain.ExitCode {
	_ = a.Effect == "read" // want "L-AP5. valor de example.com/m/internal/domain.Effect"
	switch a.Effect {
	case "read": // want "L-AP5"
	}
	switch a.Effect {
	case domain.EffectRead:
	}
	_ = domain.Effect("read")             // want "L-AP5"
	_ = domain.Action{Effect: "read"}     // want "L-AP5"
	_ = a.Effect == read                  // want "L-AP5"
	_ = a.Effect == domain.EffectRead
	_ = a.Effect == (domain.EffectRead)
	_ = "read" == "read"
	if a.Effect != domain.EffectRead {
		return domain.ExitOK
	}
	return 0 // want "L-AP5. valor de example.com/m/internal/domain.ExitCode"
}
`,
		"internal/app/vocab_test.go": `package app

import (
	"testing"

	"example.com/m/internal/domain"
)

func TestVocab(t *testing.T) {
	if vocab(domain.Action{Effect: "read"}) != 0 { // want "L-AP5" "L-AP5"
		t.Fail()
	}
}
`,
		"internal/domain/lit.go": `package domain

func lit(a Action) bool { return a.Effect == "read" }
`,
		"internal/domain/lit_test.go": `package domain_test

import (
	"testing"

	"example.com/m/internal/domain"
)

func TestLit(t *testing.T) {
	if (domain.Action{Effect: "read"}).Effect != "read" {
		t.Fail()
	}
}
`,
	})
}
