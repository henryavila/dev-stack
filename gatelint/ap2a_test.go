package main

import "testing"

const ap2aVars = `package app

import (
	"errors"
	"fmt"
)

type I interface{ M() }

type T struct{}

func (*T) M() {}

var x int // want "L-AP2a. variável de pacote x"

var ErrX = errors.New("x")

var ErrY = fmt.Errorf("y") // want "L-AP2a. variável de pacote ErrY"

var _ I = (*T)(nil)

type U struct{}

func (U) M() {}

var _ I = U{} // want "L-AP2a. variável de pacote _"

var tp = &T{} // want "L-AP2a. variável de pacote tp"

var _ I = (*T)(tp) // want "L-AP2a. variável de pacote _"

func use() int { return x }
`

const ap2aOther = `package other

import "errors"

var ErrX = errors.New("x")
`

const ap2aWrite = `package app

import (
	"errors"
	"log"
	"log/slog"

	"example.com/m/internal/other"
)

func write() {
	other.ErrX = errors.New("y") // want "L-AP2a. atribuição à variável de pacote other.ErrX"
	slog.SetDefault(nil)          // want "L-AP2a. log/slog.SetDefault"
	slog.SetLogLoggerLevel(0)     // want "L-AP2a. log/slog.SetLogLoggerLevel"
	log.SetOutput(nil)            // want "L-AP2a. log.SetOutput"
	log.SetFlags(0)               // want "L-AP2a. log.SetFlags"
	log.SetPrefix("")             // want "L-AP2a. log.SetPrefix"
}

func rangeWrite(xs []error) {
	for _, other.ErrX = range xs { // want "L-AP2a. atribuição à variável de pacote other.ErrX"
	}
	for other.ErrX = range map[error]bool{} { // want "L-AP2a. atribuição à variável de pacote other.ErrX"
	}
	for range xs {
	}
	for _, v := range xs {
		_ = v
	}
}
`

const ap2aWriteTest = `package app

import (
	"bytes"
	"errors"
	"log"
	"log/slog"
	"testing"

	"example.com/m/internal/other"
)

var testOnly = 1

func TestW(t *testing.T) {
	other.ErrX = errors.New("y") // want "L-AP2a. atribuição à variável de pacote other.ErrX"
	slog.SetDefault(nil)          // want "L-AP2a. log/slog.SetDefault"
	slog.SetLogLoggerLevel(0)     // want "L-AP2a. log/slog.SetLogLoggerLevel"
	log.SetOutput(nil)            // want "L-AP2a. log.SetOutput"
	log.SetFlags(0)               // want "L-AP2a. log.SetFlags"
	log.SetPrefix("")             // want "L-AP2a. log.SetPrefix"
	var buf bytes.Buffer
	log.New(&buf, "", 0).Print(testOnly)
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("m")
	slog.New(slog.NewTextHandler(&buf, nil)).Info("m")
	x := 1
	x++
	_ = x
}

var rangeTestErr error

func rangeTest(xs []error) {
	for _, rangeTestErr = range xs { // want "L-AP2a. atribuição à variável de pacote app.rangeTestErr"
	}
	for _, v := range xs {
		_ = v
	}
}
`

func TestAP2a(t *testing.T) {
	checkLint(t, newAP2a(fixtureConfig()), map[string]string{
		"internal/app/vars.go":       ap2aVars,
		"internal/other/other.go":    ap2aOther,
		"internal/app/write.go":      ap2aWrite,
		"internal/app/write_test.go": ap2aWriteTest,
	})
}
