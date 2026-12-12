/*
===========================================================================

classicrates_test.go - the shard's flat EXP and SP factors

===========================================================================
*/
package progression

import (
	"math"
	"testing"
)

/*
================
TestParseClassicRate

Unset, off and 1 are native; a whole number is the factor; anything else
stops the boot.
================
*/
func TestParseClassicRate(t *testing.T) {
	for value, want := range map[string]int64{"": 1, "off": 1, "OFF": 1, "1": 1, " 2 ": 2, "100": 100, "10000": ClassicRateMax} {
		got, err := ParseClassicRate(EnvClassicExpRate, value)
		if err != nil || got != want {
			t.Errorf("ParseClassicRate(%q) = %d, %v; want %d", value, got, err, want)
		}
	}
	for _, value := range []string{"0", "-3", "1.5", "on", "x2", "10001"} {
		if got, err := ParseClassicRate(EnvClassicSpRate, value); err == nil {
			t.Errorf("ParseClassicRate(%q) = %d, want an error", value, got)
		}
	}
}

/*
================
TestClassicRatesFromEnv
================
*/
func TestClassicRatesFromEnv(t *testing.T) {
	t.Setenv(EnvClassicExpRate, "")
	t.Setenv(EnvClassicSpRate, "")
	native, err := ClassicRatesFromEnv()
	if err != nil || native.Raised() || native.Notice() != "" {
		t.Fatalf("unset = %+v, %v; want native and no line", native, err)
	}
	t.Setenv(EnvClassicExpRate, "100")
	t.Setenv(EnvClassicSpRate, "50")
	rates, err := ClassicRatesFromEnv()
	if err != nil || rates != (ClassicRates{Exp: 100, SkillExp: 50}) || !rates.Raised() {
		t.Fatalf("100/50 = %+v, %v", rates, err)
	}
	t.Setenv(EnvClassicSpRate, "many")
	if _, err := ClassicRatesFromEnv(); err == nil {
		t.Fatal("a bad SP rate was accepted")
	}
}

/*
================
TestClassicRatesScale

Gains are multiplied each by its own factor; losses, zero and the zero
value pass through; the product saturates.
================
*/
func TestClassicRatesScale(t *testing.T) {
	if exp, sp := (ClassicRates{}).Scale(120, 30); exp != 120 || sp != 30 {
		t.Fatalf("zero value scaled to %d, %d", exp, sp)
	}
	rates := ClassicRates{Exp: 100, SkillExp: 2}
	if exp, sp := rates.Scale(120, 30); exp != 12000 || sp != 60 {
		t.Fatalf("Scale(120, 30) = %d, %d; want 12000, 60", exp, sp)
	}
	if exp, sp := rates.Scale(-500, 0); exp != -500 || sp != 0 {
		t.Fatalf("a loss or nothing was scaled: %d, %d", exp, sp)
	}
	if exp, _ := rates.Scale(math.MaxInt64/2, 0); exp != math.MaxInt64 {
		t.Fatalf("overflow wrapped to %d", exp)
	}
}

/*
================
TestClassicRatesNotice

The owner's line for equal factors, and a plain one for every other case.
================
*/
func TestClassicRatesNotice(t *testing.T) {
	cases := map[ClassicRates]string{
		{}:                        "",
		{Exp: 1, SkillExp: 1}:     "",
		{Exp: 100, SkillExp: 100}: "ALPHA TESTER: SERVER HAS 100X EXP (just for testing)",
		{Exp: 2}:                  "ALPHA TESTER: SERVER HAS 2X EXP (just for testing)",
		{SkillExp: 5}:             "ALPHA TESTER: SERVER HAS 5X SP (just for testing)",
		{Exp: 100, SkillExp: 50}:  "ALPHA TESTER: SERVER HAS 100X EXP AND 50X SP (just for testing)",
	}
	for rates, want := range cases {
		if got := rates.Notice(); got != want {
			t.Errorf("%+v.Notice() = %q, want %q", rates, got, want)
		}
	}
}
