/*
===========================================================================

book.go - the workers and caravans of the shard and what each is owed

Port-only, not native. The book is the one owner of every worker (whose
it is, what it leads and how far it is upgraded) and of every caravan:
who sent it, what it carries, where on its route's clock it is and how it
ended. It is kept in one file in the shard's authority directory and
rewritten whenever a caravan changes state, so a restart loses neither a
caravan on the road nor a payout.

Gold never moves here. The caller takes the fee and the goods' price
before it enters a caravan, and pays an arrival in two written steps:
the caravan is marked as being paid before the gold is given and as paid
after it. A crash between the two leaves the mark, which is never paid a
second time by itself: the log names it for the operator.

===========================================================================
*/

package empire

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// BookFile is the book's file in the Empire's state directory.
const BookFile = "empire-caravans.json"

// bookVersion is the version of the file's layout; bookVersionCaravans is
// the layout before workers, which is still read.
const (
	bookVersion         = 2
	bookVersionCaravans = 1
)

// HistoryKeep is how many ended caravans of an account stay in the book,
// for its window's history.
const HistoryKeep = 15

/*
================
State

How far a caravan is. Queued waits for a free place on the road; Walking
is on its route; Arrived has reached its town and is owed its payout;
Paying has been marked for payment; Paid and Robbed are ends.
================
*/
type State string

const (
	StateQueued  State = "queued"
	StateWalking State = "walking"
	StateArrived State = "arrived"
	StatePaying  State = "paying"
	StatePaid    State = "paid"
	StateRobbed  State = "robbed"
)

/*
================
Caravan

One hired caravan. StartMs is the wall time its route's clock read zero:
a body that fell behind moves it forward. EndedMs is when it was paid or
robbed.
================
*/
type Caravan struct {
	ID       uint64 `json:"id"`
	Division string `json:"division"`
	Account  string `json:"account"`
	Owner    string `json:"owner"`
	From     int    `json:"from"`
	To       int    `json:"to"`
	Stars    int    `json:"stars"`
	Goods    string `json:"goods"`
	Units    int    `json:"units"`
	Cost     int64  `json:"cost"`
	Fee      int64  `json:"fee"`
	Payout   int64  `json:"payout"`
	State    State  `json:"state"`
	HiredMs  int64  `json:"hiredMs"`
	StartMs  int64  `json:"startMs,omitempty"`
	EndedMs  int64  `json:"endedMs,omitempty"`
	// HP is what the caravan's body has left when it is hurt; zero is
	// unhurt. HPAtMs is the time that figure holds for and HurtMs when it
	// last took damage: recovery is worked out from them. Recovery is its
	// rate, in tenths of a percent of its hit points per step. Kept like
	// the clock: written with the next state change.
	HP       uint32 `json:"hp,omitempty"`
	HPAtMs   int64  `json:"hpAtMs,omitempty"`
	HurtMs   int64  `json:"hurtMs,omitempty"`
	Recovery int    `json:"recovery,omitempty"`
	// Due is what an arrival pays at the destination's normal price, when
	// the towns' markets decide the real payout on arrival; Payout is then
	// the estimate shown until it arrives. Zero: Payout is final.
	Due int64 `json:"due,omitempty"`
	// Worker leads the caravan; Variant is the route it takes. Actor,
	// Speed and MaxHP are what the worker's transport and upgrades made
	// of the caravan when it left: the monster row it stands as, its
	// speed in world units a second and its hit points (zero: the row's).
	Worker  uint64  `json:"worker,omitempty"`
	Variant int     `json:"variant,omitempty"`
	Actor   string  `json:"actor,omitempty"`
	Speed   float64 `json:"speed,omitempty"`
	MaxHP   uint32  `json:"maxHp,omitempty"`
}

/*
================
Worker

One hired worker of an account. Number is its place among the account's
workers, from 1. Transport is the tier it leads; Speed, Profit and
Armour are its upgrade levels.
================
*/
type Worker struct {
	ID        uint64 `json:"id"`
	Division  string `json:"division"`
	Account   string `json:"account"`
	Number    int    `json:"number"`
	Transport int    `json:"transport"`
	Speed     int    `json:"speed,omitempty"`
	Profit    int    `json:"profit,omitempty"`
	Armour    int    `json:"armour,omitempty"`
	Recovery  int    `json:"recovery,omitempty"`
	HiredMs   int64  `json:"hiredMs"`
	// Town is where the worker stands with its transport: the town it was
	// hired in, then wherever its last caravan arrived. It leads a caravan
	// only from there. Zero (a worker from before this rule) stands
	// wherever it is first sent from.
	Town int `json:"town,omitempty"`
}

/*
================
Worker.Level

The worker's level on a track.
================
*/
func (w Worker) Level(track string) int {
	switch track {
	case TrackSpeed:
		return w.Speed
	case TrackProfit:
		return w.Profit
	case TrackArmour:
		return w.Armour
	case TrackRecovery:
		return w.Recovery
	}
	return 0
}

/*
================
Worker.setLevel
================
*/
func (w *Worker) setLevel(track string, level int) {
	switch track {
	case TrackSpeed:
		w.Speed = level
	case TrackProfit:
		w.Profit = level
	case TrackArmour:
		w.Armour = level
	case TrackRecovery:
		w.Recovery = level
	}
}

/*
================
Caravan.Open

Whether the caravan still counts against its account: waiting or on the
road.
================
*/
func (c Caravan) Open() bool {
	return c.State == StateQueued || c.State == StateWalking
}

/*
================
bookFile
================
*/
type bookFile struct {
	Version  int       `json:"version"`
	NextID   uint64    `json:"nextId"`
	Caravans []Caravan `json:"caravans"`
	Workers  []Worker  `json:"workers,omitempty"`
	Fields   []Field   `json:"fields,omitempty"`
}

/*
================
Book
================
*/
type Book struct {
	mu       sync.Mutex
	dir      string
	nextID   uint64
	caravans map[uint64]*Caravan
	workers  map[uint64]*Worker
	fields   map[uint64]*Field
}

/*
================
OpenBook

Reads the book of that directory, or starts an empty one. "" keeps the
book in memory only (tests). A file that cannot be read is an error:
the shard must not start as if nobody had a caravan on the road.
================
*/
func OpenBook(dir string) (*Book, error) {
	book := &Book{dir: dir, nextID: 1, caravans: map[uint64]*Caravan{}, workers: map[uint64]*Worker{}, fields: map[uint64]*Field{}}
	if dir == "" {
		return book, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("empire: state directory: %w", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, BookFile))
	if errors.Is(err, fs.ErrNotExist) {
		return book, nil
	}
	if err != nil {
		return nil, fmt.Errorf("empire: read %s: %w", BookFile, err)
	}
	var file bookFile
	if err := json.Unmarshal(raw, &file); err != nil || file.Version != bookVersion && file.Version != bookVersionCaravans {
		return nil, fmt.Errorf("empire: %s is not a book of version %d (%v)", BookFile, bookVersion, err)
	}
	for i := range file.Workers {
		worker := file.Workers[i]
		if worker.ID == 0 || worker.ID >= file.NextID || book.workers[worker.ID] != nil || worker.Number < 1 || worker.Transport < 1 {
			return nil, fmt.Errorf("empire: %s holds an invalid worker %d", BookFile, worker.ID)
		}
		book.workers[worker.ID] = &worker
	}
	for i := range file.Fields {
		field := file.Fields[i]
		if field.ID == 0 || field.ID >= file.NextID || book.fields[field.ID] != nil || book.workers[field.ID] != nil || field.Town < 1 {
			return nil, fmt.Errorf("empire: %s holds an invalid field worker %d", BookFile, field.ID)
		}
		book.fields[field.ID] = &field
	}
	for i := range file.Caravans {
		caravan := file.Caravans[i]
		if caravan.ID == 0 || caravan.ID >= file.NextID || book.caravans[caravan.ID] != nil || book.workers[caravan.ID] != nil ||
			book.fields[caravan.ID] != nil ||
			caravan.Payout < 0 || caravan.Units < 0 {
			return nil, fmt.Errorf("empire: %s holds an invalid caravan %d", BookFile, caravan.ID)
		}
		book.caravans[caravan.ID] = &caravan
	}
	if file.NextID > book.nextID {
		book.nextID = file.NextID
	}
	return book, nil
}

/*
================
Book.saveLocked

Rewrites the file atomically (stage, then rename).
================
*/
func (b *Book) saveLocked() error {
	if b.dir == "" {
		return nil
	}
	file := bookFile{Version: bookVersion, NextID: b.nextID, Caravans: b.listLocked(func(Caravan) bool { return true }),
		Workers: b.workersLocked(func(Worker) bool { return true }), Fields: b.fieldsLocked(func(Field) bool { return true })}
	raw, err := json.Marshal(file)
	if err != nil {
		return fmt.Errorf("empire: encode book: %w", err)
	}
	staged, err := os.CreateTemp(b.dir, ".empire-caravans-*")
	if err != nil {
		return fmt.Errorf("empire: stage book: %w", err)
	}
	name := staged.Name()
	if _, err := staged.Write(raw); err != nil {
		staged.Close()
		os.Remove(name)
		return fmt.Errorf("empire: write book: %w", err)
	}
	if err := staged.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("empire: close book: %w", err)
	}
	if err := os.Rename(name, filepath.Join(b.dir, BookFile)); err != nil {
		os.Remove(name)
		return fmt.Errorf("empire: replace book: %w", err)
	}
	return nil
}

/*
================
Book.listLocked

Copies of the caravans the test admits, by id.
================
*/
func (b *Book) listLocked(admit func(Caravan) bool) []Caravan {
	list := make([]Caravan, 0, len(b.caravans))
	for _, caravan := range b.caravans {
		if admit(*caravan) {
			list = append(list, *caravan)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list
}

/*
================
Book.List

Copies of the caravans the test admits, by id.
================
*/
func (b *Book) List(admit func(Caravan) bool) []Caravan {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.listLocked(admit)
}

/*
================
Book.OpenOf

How many caravans of the account are waiting or on the road.
================
*/
func (b *Book) OpenOf(account string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.openOfLocked(account)
}

func (b *Book) openOfLocked(account string) int {
	open := 0
	for _, caravan := range b.caravans {
		if caravan.Account == account && caravan.Open() {
			open++
		}
	}
	return open
}

/*
================
Book.workersLocked

Copies of the workers the test admits, by id.
================
*/
func (b *Book) workersLocked(admit func(Worker) bool) []Worker {
	list := make([]Worker, 0, len(b.workers))
	for _, worker := range b.workers {
		if admit(*worker) {
			list = append(list, *worker)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list
}

/*
================
Book.Workers

Copies of an account's workers in a division, in the order they were
hired.
================
*/
func (b *Book) Workers(division, account string) []Worker {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.workersLocked(func(w Worker) bool { return w.Division == division && w.Account == account })
}

/*
================
Book.Busy

The open caravan a worker leads, if it leads one.
================
*/
func (b *Book) Busy(worker uint64) (Caravan, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.busyLocked(worker)
}

func (b *Book) busyLocked(worker uint64) (Caravan, bool) {
	for _, caravan := range b.caravans {
		if caravan.Worker == worker && caravan.Open() {
			return *caravan, true
		}
	}
	return Caravan{}, false
}

// ErrNoWorker refuses what needs a worker the account does not have, one
// that is on the road already, or one more worker than the shard sells.
var ErrNoWorker = errors.New("empire: no such free worker of the account")

/*
================
Book.HireWorker

Writes the account's next worker into the book, leading the first
transport, and answers it. The caller has taken its price already and
gives it back when this refuses: the account has most workers already,
or the file cannot be written.
================
*/
func (b *Book) HireWorker(division, account string, most int, nowMs int64) (Worker, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	owned := len(b.workersLocked(func(w Worker) bool { return w.Division == division && w.Account == account }))
	if owned >= most {
		return Worker{}, ErrNoWorker
	}
	worker := Worker{ID: b.nextID, Division: division, Account: account, Number: owned + 1, Transport: 1, HiredMs: nowMs}
	b.nextID++
	b.workers[worker.ID] = &worker
	if err := b.saveLocked(); err != nil {
		delete(b.workers, worker.ID)
		b.nextID--
		return Worker{}, err
	}
	return worker, nil
}

/*
================
Book.Station

Places one of an account's workers in a town: where it was just hired.
================
*/
func (b *Book) Station(id uint64, account string, town int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	worker := b.workers[id]
	if worker == nil || worker.Account != account {
		return ErrNoWorker
	}
	before := worker.Town
	worker.Town = town
	if err := b.saveLocked(); err != nil {
		worker.Town = before
		return err
	}
	return nil
}

/*
================
Book.Improve

Moves one of an account's workers one step up: to the next transport
(track ""), which sets its upgrade levels back to nothing, or to the next
level of an upgrade track, but only from the
step the caller priced, so a doubled request buys one step. The caller
has taken the price already and gives it back when this refuses.
================
*/
func (b *Book) Improve(id uint64, account, track string, from int) (Worker, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	worker := b.workers[id]
	if worker == nil || worker.Account != account {
		return Worker{}, ErrNoWorker
	}
	before := *worker
	if track == "" {
		if worker.Transport != from {
			return Worker{}, ErrNoWorker
		}
		// The upgrades were the old animal's: the new one starts anew.
		worker.Transport, worker.Speed, worker.Profit, worker.Armour, worker.Recovery = from+1, 0, 0, 0, 0
	} else {
		if worker.Level(track) != from {
			return Worker{}, ErrNoWorker
		}
		worker.setLevel(track, from+1)
	}
	if err := b.saveLocked(); err != nil {
		*worker = before
		return Worker{}, err
	}
	return *worker, nil
}

/*
================
Book.Enter

Writes a new caravan into the book as queued, and answers it with its id.
Its worker must be the account's and lead no open caravan. The caller
has taken the gold already; a refusal here must give it back.
================
*/
func (b *Book) Enter(caravan Caravan, nowMs int64) (Caravan, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	worker := b.workers[caravan.Worker]
	if worker == nil || worker.Account != caravan.Account || worker.Division != caravan.Division {
		return Caravan{}, ErrNoWorker
	}
	if _, busy := b.busyLocked(caravan.Worker); busy {
		return Caravan{}, ErrNoWorker
	}
	if worker.Town != 0 && worker.Town != caravan.From {
		return Caravan{}, ErrNoWorker
	}
	stoodIn := worker.Town
	worker.Town = caravan.From
	caravan.ID, caravan.State, caravan.HiredMs, caravan.StartMs, caravan.EndedMs = b.nextID, StateQueued, nowMs, 0, 0
	b.nextID++
	b.caravans[caravan.ID] = &caravan
	if err := b.saveLocked(); err != nil {
		delete(b.caravans, caravan.ID)
		b.nextID--
		worker.Town = stoodIn
		return Caravan{}, err
	}
	return caravan, nil
}

/*
================
Book.Depart

Lets the longest-waiting caravans onto the road while it has room, and
answers those that left. Of every account's ended caravans only the
newest HistoryKeep stay; older ones are dropped on the way.
================
*/
func (b *Book) Depart(onRoad int, nowMs int64) ([]Caravan, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	walking, changed := 0, false
	ended := map[string][]*Caravan{}
	for _, caravan := range b.caravans {
		switch caravan.State {
		case StateWalking:
			walking++
		case StatePaid, StateRobbed:
			key := caravan.Division + "\x00" + caravan.Account
			ended[key] = append(ended[key], caravan)
		}
	}
	for _, list := range ended {
		if len(list) <= HistoryKeep {
			continue
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].EndedMs != list[j].EndedMs {
				return list[i].EndedMs > list[j].EndedMs
			}
			return list[i].ID > list[j].ID
		})
		for _, old := range list[HistoryKeep:] {
			delete(b.caravans, old.ID)
			changed = true
		}
	}
	var left []Caravan
	for _, waiting := range b.listLocked(func(c Caravan) bool { return c.State == StateQueued }) {
		if walking >= onRoad {
			break
		}
		caravan := b.caravans[waiting.ID]
		caravan.State, caravan.StartMs = StateWalking, nowMs
		left = append(left, *caravan)
		walking++
		changed = true
	}
	if !changed {
		return nil, nil
	}
	return left, b.saveLocked()
}

/*
================
Book.Delay

Moves a walking caravan's clock: its route reads elapsedMs at nowMs. Not
written to the file at once; the next state change carries it, and a
restart in between only lets the caravan keep its older, earlier clock.
================
*/
func (b *Book) Delay(id uint64, elapsedMs, nowMs int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if caravan := b.caravans[id]; caravan != nil && caravan.State == StateWalking {
		caravan.StartMs = nowMs - elapsedMs
	}
}

/*
================
Book.Price

Sets what a walking caravan pays when it arrives: the towns' markets name
the figure as it reaches its destination. Written with the arrival.
================
*/
func (b *Book) Price(id uint64, payout int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if caravan := b.caravans[id]; caravan != nil && caravan.State == StateWalking && payout >= 0 {
		// Due is spent with it: the load is priced once.
		caravan.Payout, caravan.Due = payout, 0
	}
}

/*
================
Book.Hurt

Notes what a walking caravan's body has left of its hit points (zero is
unhurt), the time that figure holds for and when it last took damage.
Kept like Delay's clock.
================
*/
func (b *Book) Hurt(id uint64, hp uint32, atMs, hurtMs int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if caravan := b.caravans[id]; caravan != nil && caravan.State == StateWalking {
		caravan.HP, caravan.HPAtMs, caravan.HurtMs = hp, atMs, hurtMs
	}
}

/*
================
Book.Move

Takes a caravan from one state to the next and writes the book. False
when the caravan is not in the state the step starts from: every step
happens once.
================
*/
func (b *Book) Move(id uint64, from, to State, nowMs int64) (Caravan, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	caravan := b.caravans[id]
	if caravan == nil || caravan.State != from {
		return Caravan{}, false, nil
	}
	before := *caravan
	caravan.State = to
	if to == StatePaid || to == StateRobbed {
		caravan.EndedMs = nowMs
	}
	// A caravan that arrives leaves its worker in the town it reached; a
	// robbed one's worker is back where it set out from.
	worker, stoodIn := b.workers[caravan.Worker], 0
	if worker != nil {
		stoodIn = worker.Town
		if to == StateArrived {
			worker.Town = caravan.To
		}
	}
	if err := b.saveLocked(); err != nil {
		*caravan = before
		if worker != nil {
			worker.Town = stoodIn
		}
		return Caravan{}, false, err
	}
	return *caravan, true, nil
}
