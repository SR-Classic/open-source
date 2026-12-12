/*
===========================================================================

field.go - field workers: a town's goods grown by its players

Port-only, not native. A field worker is hired in a town and never
leaves it. It grows that town's trade goods at a steady rate into its
store, which holds a number of hours' harvest; a full store stops the
work, so the fields want a visit. At the town's board the owner delivers
the harvest: it goes into the town's market, as much as the market has
room for, and the town pays for what it takes at a share of the goods'
normal price. What the market cannot take stays in the stores.

The book only keeps since when each field worker has been growing what
is in its store; the harvest is arithmetic on that time, so a field costs
the server nothing while nobody looks.

===========================================================================
*/

package empire

import "sort"

/*
================
Field

One field worker of an account in a town. Number is its place among the
account's field workers of that town, from 1. SinceMs is the time from
which its store has been filling.
================
*/
type Field struct {
	ID       uint64 `json:"id"`
	Division string `json:"division"`
	Account  string `json:"account"`
	Town     int    `json:"town"`
	Number   int    `json:"number"`
	SinceMs  int64  `json:"sinceMs"`
}

/*
================
FieldRule

How the shard's fields grow: pieces an hour, and the hours a store holds.
================
*/
type FieldRule struct {
	PerHour      int
	StorageHours int
	// IntervalMs is how often grown goods reach the store: they arrive in
	// one batch per interval, not piece by piece, so standing at the
	// board and selling every second yields nothing between two batches.
	IntervalMs int64
}

/*
================
FieldRule.stored

What a field worker has in its store at nowMs, in pieces (with the part
of a piece that is still growing): what the whole intervals since it
began have brought in.
================
*/
func (r FieldRule) stored(field Field, nowMs int64) float64 {
	grown := r.grownMs(field, nowMs)
	if r.IntervalMs > 0 {
		grown -= grown % r.IntervalMs
	}
	return float64(r.PerHour) * float64(grown) / hourMs
}

/*
================
FieldRule.grownMs

How long a field worker has been growing what it holds, up to the time
that fills its store.
================
*/
func (r FieldRule) grownMs(field Field, nowMs int64) int64 {
	grown := nowMs - field.SinceMs
	if full := int64(r.StorageHours) * hourMs; grown > full {
		grown = full
	}
	return max(grown, 0)
}

/*
================
Book.fieldsLocked

Copies of the field workers the test admits, by id.
================
*/
func (b *Book) fieldsLocked(admit func(Field) bool) []Field {
	list := make([]Field, 0, len(b.fields))
	for _, field := range b.fields {
		if admit(*field) {
			list = append(list, *field)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list
}

/*
================
Book.Fields

Copies of an account's field workers in one town, in the order they were
hired.
================
*/
func (b *Book) Fields(division, account string, town int) []Field {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.fieldsLocked(func(f Field) bool { return f.Division == division && f.Account == account && f.Town == town })
}

/*
================
Book.Stored

What an account's field workers of one town have in their stores at
nowMs, in whole pieces.
================
*/
func (b *Book) Stored(division, account string, town int, rule FieldRule, nowMs int64) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	total := 0.0
	for _, field := range b.fields {
		if field.Division == division && field.Account == account && field.Town == town {
			total += rule.stored(*field, nowMs)
		}
	}
	return int(total)
}

/*
================
Book.HireField

Writes the account's next field worker of a town into the book, its
store empty, and answers it. The caller has taken its price already and
gives it back when this refuses: the account has most field workers
there already, or the file cannot be written.
================
*/
func (b *Book) HireField(division, account string, town, most int, nowMs int64) (Field, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	owned := len(b.fieldsLocked(func(f Field) bool { return f.Division == division && f.Account == account && f.Town == town }))
	if owned >= most {
		return Field{}, ErrNoWorker
	}
	field := Field{ID: b.nextID, Division: division, Account: account, Town: town, Number: owned + 1, SinceMs: nowMs}
	b.nextID++
	b.fields[field.ID] = &field
	if err := b.saveLocked(); err != nil {
		delete(b.fields, field.ID)
		b.nextID--
		return Field{}, err
	}
	return field, nil
}

/*
================
Book.Harvest

Delivers what an account's field workers of one town have in their
stores. deliver is handed the whole pieces and answers how many the
town's market took; every store keeps its share of what was not taken,
and goes on growing from there. Answers the pieces taken.
================
*/
func (b *Book) Harvest(division, account string, town int, rule FieldRule, nowMs int64, deliver func(pieces int) int) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var mine []*Field
	total := 0.0
	for _, field := range b.fields {
		if field.Division == division && field.Account == account && field.Town == town {
			mine = append(mine, field)
			total += rule.stored(*field, nowMs)
		}
	}
	pieces := int(total)
	if pieces <= 0 {
		return 0, nil
	}
	taken := min(max(deliver(pieces), 0), pieces)
	if taken == 0 {
		return 0, nil
	}
	before := make([]int64, len(mine))
	left := (total - float64(taken)) / total
	for i, field := range mine {
		before[i] = field.SinceMs
		// The store keeps this share of what it held, and the field what
		// it has grown towards its next batch: the time it has been
		// growing is set back to the time that much takes.
		// Counted in time, not in pieces, so no rounding moves a batch.
		grown := rule.grownMs(*field, nowMs)
		growing := int64(0)
		if rule.IntervalMs > 0 {
			growing = grown % rule.IntervalMs
		}
		field.SinceMs = nowMs - growing - int64(float64(grown-growing)*left)
	}
	if err := b.saveLocked(); err != nil {
		for i, field := range mine {
			field.SinceMs = before[i]
		}
		return 0, err
	}
	return taken, nil
}
