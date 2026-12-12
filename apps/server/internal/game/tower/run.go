/*
===========================================================================

run.go - one player's climb, as a clock and a count

Port-only, not native (the Tower of Death, tower.go). Run is the pure
programme of a climb: it knows which floor the player stands on, how many
of its monsters have been sent in, how long the floor's clock still runs
and how many monsters the whole climb has cost. It creates nothing and
moves nobody: the caller tells it the time, how many monsters still live
and whether the player does, and reads back what to do (Step).

A floor is played like this. A short countdown, then a first group of its
monsters comes in, and for every monster the player kills two more follow
until the floor's count is reached (the whole floor at
once was far too many). So the player's own pace sets how fast the floor
fills, and the arena never holds more than MaxAlive. The floor's clock
runs from the first group. The floor is passed when every monster has been
sent in and none lives. On a floor with a boss (every fifth, tower.go) the
boss comes when the last of them is dead, on the same clock, and the floor
is passed when the boss is.

After every fifth floor the climb rests: no monster
comes and no clock runs while the player decides to go on or to leave with
what he has secured. He has BreakMs for it; not deciding is leaving.

The climb ends three seconds after the player dies, when the clock runs
out, when he leaves at a rest, or when the last floor of the table is
passed.

What a climb has secured is the last fifth floor it passed: dying on floor
27 pays what floor 25 pays.

===========================================================================
*/

package tower

// The pace of a climb, in milliseconds and monsters.
const (
	// FirstCountdownMs is the wait before floor 1, long enough for the
	// arena to load and for the player to get ready (twice the first ten
	// seconds); NextCountdownMs is the breath between
	// two floors.
	FirstCountdownMs = 20000
	NextCountdownMs  = 3000
	// OpeningSize is the first group of a floor, PerKill how many monsters
	// follow each one the player kills, and MaxAlive what the arena holds
	// at once: what is owed beyond it waits for room.
	OpeningSize = 8
	PerKill     = 2
	MaxAlive    = 20
	// DeathReturnMs is how long a fallen player lies in the arena before he
	// is taken home.
	DeathReturnMs = 3000
	// TierFloors is the step of the rewards: every fifth floor secures one,
	// may hold a boss and is followed by a rest.
	TierFloors = 5
	// BreakMs is how long the player may rest and decide after a fifth floor.
	BreakMs = 300000
)

// End says why a climb is over.
type End int

const (
	// Running is a climb that is not over.
	Running End = iota
	// EndDeath is the player's death.
	EndDeath
	// EndTime is a floor's clock running out.
	EndTime
	// EndTop is the table's last floor passed.
	EndTop
	// EndLeft is the player leaving at a rest, by his word or by its clock.
	EndLeft
)

/*
================
Run

One climb. Floor is the floor being played (1 at the start), Passed the
floors behind the player, Kills every monster of the climb that died.
================
*/
type Run struct {
	Floor  int
	Passed int
	Kills  int
	// fightAt is when the floor's first group comes; deadline when its clock
	// runs out (0 during the countdown).
	fightAt  int64
	deadline int64
	// diedAt is when the player fell (0 while he lives).
	diedAt int64
	// floorKills is how many monsters of this floor died.
	floorKills int
	// sent is how many of the floor's monsters have come in.
	sent int
	// second is the last countdown second announced.
	second int
	// bossSent is whether the floor's boss has come.
	bossSent bool
	// breakUntil is when the rest after a fifth floor ends (0 outside one);
	// left is the player's word to leave at it.
	breakUntil int64
	left       bool
}

/*
================
Step

What the caller does after one Advance. Countdown is a second to announce
(0 for none). Spawn is how many monsters of the floor to send in now.
Boss says the floor's boss comes now. Cleared is the floor just passed and
Break whether a rest began with it. Ended is why the climb is over.
================
*/
type Step struct {
	Countdown int
	Spawn     int
	Boss      bool
	Cleared   int
	Break     bool
	Ended     End
}

/*
================
New

A climb that starts now, on floor 1.
================
*/
func New(now int64) Run {
	return Run{Floor: 1, fightAt: now + FirstCountdownMs}
}

/*
================
Run.Kill

One monster of the climb died.
================
*/
func (r *Run) Kill() {
	r.Kills++
	r.floorKills++
}

/*
================
Run.Secured

The floor whose reward the climb has secured: the last fifth floor passed,
0 before the first.
================
*/
func (r *Run) Secured() int {
	return r.Passed / TierFloors * TierFloors
}

/*
================
Run.RemainingMs

The time left on the floor's clock; during the countdown, the whole clock.
================
*/
func (r *Run) RemainingMs(now int64, floor Floor) int64 {
	if r.deadline == 0 {
		return int64(floor.Seconds) * 1000
	}
	return max(r.deadline-now, 0)
}

/*
================
Run.Advance

One look at the climb. floor is the floor being played, alive how many of
its monsters live, dead whether the player lies dead, last the table's
last floor. Monsters that could not be placed are reported back with
Unsend.
================
*/
func (r *Run) Advance(now int64, floor Floor, alive int, dead bool, last int) Step {
	var step Step
	// A death ends the climb, but not at once: the player sees himself fall
	// first. Nothing else happens in those seconds, and
	// nothing undoes the death.
	if dead && r.diedAt == 0 {
		r.diedAt = now
	}
	if r.diedAt != 0 {
		if now-r.diedAt >= DeathReturnMs {
			step.Ended = EndDeath
		}
		return step
	}
	if r.breakUntil != 0 {
		if r.left || now >= r.breakUntil {
			step.Ended = EndLeft
		}
		return step
	}
	if now < r.fightAt {
		if second := int((r.fightAt - now + 999) / 1000); second != r.second {
			r.second, step.Countdown = second, second
		}
		return step
	}
	if r.deadline == 0 {
		r.deadline = now + int64(floor.Seconds)*1000
	}
	empty := r.sent >= floor.Count && alive == 0
	if empty && (len(floor.Boss) == 0 || r.bossSent) {
		step.Cleared = r.Floor
		r.Passed = r.Floor
		if r.Floor >= last {
			step.Ended = EndTop
			return step
		}
		if r.Floor%TierFloors == 0 {
			// The rest: the floor stays the one just passed until the player
			// goes on (Continue).
			r.breakUntil, r.deadline, step.Break = now+BreakMs, 0, true
			return step
		}
		r.next(now)
		return step
	}
	if now >= r.deadline {
		step.Ended = EndTime
		return step
	}
	if empty {
		r.bossSent, step.Boss = true, true
		return step
	}
	// What the floor owes by now: the first group and PerKill for every
	// kill. An empty arena is always owed its next monsters, so a death the
	// climb did not count can never leave the player alone with the clock.
	owed := min(OpeningSize+PerKill*r.floorKills, floor.Count)
	if alive == 0 {
		owed = max(owed, min(r.sent+PerKill, floor.Count))
	}
	step.Spawn = max(min(owed-r.sent, MaxAlive-alive), 0)
	r.sent += step.Spawn
	return step
}

/*
================
Run.next

The next floor, after its short countdown.
================
*/
func (r *Run) next(now int64) {
	r.Floor++
	r.sent, r.deadline, r.second, r.floorKills, r.bossSent = 0, 0, 0, 0, false
	r.breakUntil = 0
	r.fightAt = now + NextCountdownMs
}

/*
================
Run.Resting

Whether the climb is at a rest.
================
*/
func (r *Run) Resting() bool {
	return r.breakUntil != 0
}

/*
================
Run.Continue

The player's word to go on. False outside a rest, and once he has said he
leaves.
================
*/
func (r *Run) Continue(now int64) bool {
	if r.breakUntil == 0 || r.left || r.diedAt != 0 {
		return false
	}
	r.next(now)
	return true
}

/*
================
Run.Leave

The player's word to leave with what he has secured. False outside a rest.
================
*/
func (r *Run) Leave() bool {
	if r.breakUntil == 0 {
		return false
	}
	r.left = true
	return true
}

/*
================
Run.UnsendBoss

Takes back a boss that found no ground, so the floor sends it again.
================
*/
func (r *Run) UnsendBoss() {
	r.bossSent = false
}

/*
================
Run.Unsend

Takes back monsters that found no ground, so the floor still sends them.
================
*/
func (r *Run) Unsend(count int) {
	r.sent = max(r.sent-count, 0)
}
