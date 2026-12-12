/*
===========================================================================

classicrates.go - the shard's flat EXP and SP factors

Port-only, not native (SRO_SR_CLASSIC_EXP_RATE, SRO_SR_CLASSIC_SP_RATE): the
original pays what its tables say. A shard may
multiply the experience and the skill experience a player gains from a
monster kill and from a quest reward by one whole factor each, for a test
stage or a timed event. Unset, "off" or 1 is native.

The factors are flat, unlike the beta growth's pace per level
(growth.go), and reach only those two grants: their owners
(action/reward_group.go, quest/runtime.go) call Scale before the grant
goes to the progression updater. Quest gold and items, pet experience,
job experience, PvP rewards and every loss stay as they are. A shard
that runs both the beta growth and a factor gets both, one after the
other.

While a factor is above 1 every login reads one line that says so
(Notice; action/classicrates.go sends it).

===========================================================================
*/
package progression

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

const (
	EnvClassicExpRate = "SRO_SR_CLASSIC_EXP_RATE"
	EnvClassicSpRate  = "SRO_SR_CLASSIC_SP_RATE"
	// ClassicRateMax bounds a factor: far above any stage's need, and low
	// enough that the largest native reward times it stays inside int64.
	ClassicRateMax = 10000
	classicRateOne = 1
)

// The login line, with the configured numbers. Equal
// factors read as his one line; a shard that raises only one of the two,
// or each to another number, says exactly that.
const (
	classicRateNoticeExp  = "ALPHA TESTER: SERVER HAS %dX EXP (just for testing)"
	classicRateNoticeSp   = "ALPHA TESTER: SERVER HAS %dX SP (just for testing)"
	classicRateNoticeEach = "ALPHA TESTER: SERVER HAS %dX EXP AND %dX SP (just for testing)"
)

/*
================
ClassicRates

The two factors. The zero value is native, as is a factor of 1.
================
*/
type ClassicRates struct {
	Exp      int64
	SkillExp int64
}

/*
================
ParseClassicRate

One factor from its setting: "", "off" or "1" is native (1), a whole
number up to ClassicRateMax is that factor, anything else is refused, so
a typing mistake stops the boot instead of running a wrong rate.
================
*/
func ParseClassicRate(name, value string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "off") {
		return classicRateOne, nil
	}
	rate, err := strconv.ParseInt(value, 10, 64)
	if err != nil || rate < classicRateOne || rate > ClassicRateMax {
		return 0, fmt.Errorf("%s=%q: want off or a whole number from 1 to %d", name, value, ClassicRateMax)
	}
	return rate, nil
}

/*
================
ClassicRatesFromEnv
================
*/
func ClassicRatesFromEnv() (ClassicRates, error) {
	exp, err := ParseClassicRate(EnvClassicExpRate, os.Getenv(EnvClassicExpRate))
	if err != nil {
		return ClassicRates{}, err
	}
	sp, err := ParseClassicRate(EnvClassicSpRate, os.Getenv(EnvClassicSpRate))
	if err != nil {
		return ClassicRates{}, err
	}
	return ClassicRates{Exp: exp, SkillExp: sp}, nil
}

/*
================
ClassicRates.Raised

Whether either factor is above 1.
================
*/
func (r ClassicRates) Raised() bool {
	return r.Exp > classicRateOne || r.SkillExp > classicRateOne
}

/*
================
ClassicRates.Scale

A gain times its factor; a loss, zero and a native factor pass through.
The product saturates instead of wrapping.
================
*/
func (r ClassicRates) Scale(exp, skillExp int64) (int64, int64) {
	return classicRateTimes(exp, r.Exp), classicRateTimes(skillExp, r.SkillExp)
}

/*
================
classicRateTimes
================
*/
func classicRateTimes(amount, rate int64) int64 {
	if amount <= 0 || rate <= classicRateOne {
		return amount
	}
	if amount > math.MaxInt64/rate {
		return math.MaxInt64
	}
	return amount * rate
}

/*
================
ClassicRates.Notice

The login line, or "" while both factors are native.
================
*/
func (r ClassicRates) Notice() string {
	exp, sp := max(r.Exp, classicRateOne), max(r.SkillExp, classicRateOne)
	switch {
	case exp == classicRateOne && sp == classicRateOne:
		return ""
	case exp == sp, sp == classicRateOne:
		return fmt.Sprintf(classicRateNoticeExp, exp)
	case exp == classicRateOne:
		return fmt.Sprintf(classicRateNoticeSp, sp)
	}
	return fmt.Sprintf(classicRateNoticeEach, exp, sp)
}
