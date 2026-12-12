/*
===========================================================================

match.go - the board of a running team match (0x3FE4)

Port-only, not native. While a lobby mode with a score runs (Team
Deathmatch, action/teammatch.go), every player inside is sent the whole
board: the two teams' scores, the time left, and one row per player. The
board is small (two full teams) and changes only on a kill, so it is sent
whole each time and the client asks for nothing: the score beside the
clock and the statistics window both read the last board.

===========================================================================
*/

package classicmenu

import "encoding/json"

// OpMatch is the opcode of a match board.
const OpMatch uint16 = 0x3FE4

// MaxMatchRows bounds the rows of one board; the client refuses more.
const MaxMatchRows = 64

// The words a finished match says to one player.
const (
	MatchWin  = "WIN"
	MatchLose = "LOSE"
	MatchDraw = "DRAW"
	// MatchCancelled is a match that ended early: a team was empty.
	MatchCancelled = "CANCELLED"
)

/*
================
MatchRow

One player of the match. Masteries are the ids of his two most trained
masteries (0 for none); Left marks a player who is no longer inside.
================
*/
type MatchRow struct {
	Name      string    `json:"name"`
	Race      string    `json:"race"`
	Masteries [2]uint32 `json:"masteries"`
	Guild     string    `json:"guild"`
	Team      int       `json:"team"`
	Kills     int       `json:"kills"`
	Deaths    int       `json:"deaths"`
	Assists   int       `json:"assists"`
	// Captures is how many capture points of a Conquest the player helped
	// to take: he stood in the point when it became his team's.
	Captures int  `json:"captures,omitempty"`
	Left     bool `json:"left,omitempty"`
}

/*
================
Match

The board as one player reads it: Team is his own side, Result is empty
while the match runs. RespawnMs is the time until he is revived at his
camp while he lies dead, 0 while he lives.
================
*/
type Match struct {
	Title       string     `json:"title"`
	Team        int        `json:"team"`
	Score       [2]int     `json:"score"`
	RemainingMs int64      `json:"remainingMs"`
	RespawnMs   int64      `json:"respawnMs,omitempty"`
	Result      string     `json:"result,omitempty"`
	Rows        []MatchRow `json:"rows"`
	// Goal is the score that ends the match at once, 0 for a match that
	// only its clock ends. Points are the capture points of a Conquest.
	Goal    int           `json:"goal,omitempty"`
	Points  []MatchPoint  `json:"points,omitempty"`
	Carrier *MatchCarrier `json:"carrier,omitempty"`
	// A match of rounds (Tag Team): the round that runs or comes next of
	// how many, the time until it begins while the pause before it runs,
	// and Down for a reader who lies dead with no way back into the round.
	Round   int   `json:"round,omitempty"`
	Rounds  int   `json:"rounds,omitempty"`
	PauseMs int64 `json:"pauseMs,omitempty"`
	Down    bool  `json:"down,omitempty"`
	// Notice is a line the match shows in the middle of the screen while
	// it holds: who took the round that was just decided.
	Notice string `json:"notice,omitempty"`
}

// MaxMatchPoints bounds the capture points of one board.
const MaxMatchPoints = 16

/*
================
MatchPoint

One capture point as one player reads it: where it is and how far it
reaches, who owns it (-1 nobody, else the team), who is taking it (-1
nobody) and for how long of the time it needs, whether both teams stand
in it, and whether the reader himself stands in it.
================
*/
type MatchPoint struct {
	Name       string  `json:"name"`
	Region     uint16  `json:"region"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Z          float64 `json:"z"`
	Radius     int     `json:"radius"`
	Owner      int     `json:"owner"`
	Taker      int     `json:"taker"`
	ProgressMs int64   `json:"progressMs"`
	NeedMs     int64   `json:"needMs"`
	Contested  bool    `json:"contested,omitempty"`
	Inside     bool    `json:"inside,omitempty"`
	// Verb is what a team's count in the point is called ("Capturing"
	// when left out), Idle the line a player reads who stands in his own
	// team's point while nothing counts, and Flag marks the circle of a
	// lying flag, which the client draws with a flag over it.
	Verb string `json:"verb,omitempty"`
	Idle string `json:"idle,omitempty"`
	Flag bool   `json:"flag,omitempty"`
}

/*
================
MatchCarrier

Who carries the flag of a Capture the Flag: his name, his object id in
the world (the client marks him by it), his team, and whether the reader
is he.
================
*/
type MatchCarrier struct {
	Name string `json:"name"`
	Gid  uint32 `json:"gid"`
	Team int    `json:"team"`
	// Self says the reader himself is the carrier.
	Self bool `json:"self,omitempty"`
}

// matchProjection is the 0x3FE4 body.
type matchProjection struct {
	Version int `json:"version"`
	Match
}

/*
================
EncodeMatch

The 0x3FE4 body. Rows past the bound are left out and every text is cut
to its bound.
================
*/
func EncodeMatch(match Match) []byte {
	rows := make([]MatchRow, 0, min(len(match.Rows), MaxMatchRows))
	for _, row := range match.Rows {
		if len(rows) == MaxMatchRows {
			break
		}
		row.Name = cutRunes(row.Name, MaxTitleRunes)
		row.Guild = cutRunes(row.Guild, MaxTitleRunes)
		rows = append(rows, row)
	}
	match.Title = cutRunes(match.Title, MaxTitleRunes)
	match.Notice = cutRunes(match.Notice, MaxTitleRunes)
	match.Rows = rows
	if len(match.Points) > MaxMatchPoints {
		match.Points = match.Points[:MaxMatchPoints]
	}
	points := make([]MatchPoint, len(match.Points))
	for index, point := range match.Points {
		point.Name = cutRunes(point.Name, MaxPointNameRunes)
		point.Verb = cutRunes(point.Verb, MaxTitleRunes)
		point.Idle = cutRunes(point.Idle, MaxTitleRunes)
		points[index] = point
	}
	match.Points = points
	if match.RemainingMs < 0 {
		match.RemainingMs = 0
	}
	if match.RespawnMs < 0 {
		match.RespawnMs = 0
	}
	// Only bounded numbers and text: marshalling cannot fail.
	payload, _ := json.Marshal(matchProjection{Version: ProjectionVersion, Match: match})
	return payload
}
