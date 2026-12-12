/*
===========================================================================

boards.go - the rankings as a reader inside the game process asks for them

Port-only, not native. SR:Classic's in-game menu shows the same rankings
the community site reads (rankings.go, guilds.go). These two accessors
hand it the orderings the service already keeps: built once per shared
snapshot, with hidden characters left out, so the game and the site can
never disagree and a reader in the game costs no extra sort.

The slices are the service's own. A caller reads them and keeps nothing.

===========================================================================
*/
package publicstats

import "fmt"

/*
================
Service.PlayerBoard

Every visible player in the ordering by: level, uniques, gear, trader,
hunter, thief or pk. An unknown ordering is an error.
================
*/
func (s *Service) PlayerBoard(by string) ([]RankingRow, error) {
	switch by {
	case rankByLevel, rankByUniques, rankByGear, rankByTrader, rankByHunter, rankByThief, rankByPK:
	default:
		return nil, fmt.Errorf("publicstats: %q is not a player board", by)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rankedRows(rankingKey{by: by})
}

/*
================
Service.GuildBoard

Every guild in the site's standing order: level, then members, then name.
================
*/
func (s *Service) GuildBoard() []GuildRow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadGuilds()
}
