/*
===========================================================================

wiring_classicmenu.go - the in-game menu's rankings, from the site's service

Port-only, not native. SR:Classic's in-game menu (SRO_SR_CLASSIC_MENU,
game/classicmenu) shows rankings. The shard already ranks its players and
guilds for the community site (agent/publicstats): this adapter hands the
menu those same orderings, so the game and the site never disagree and
the menu sorts nothing itself. The service keeps its orderings fresh on
its own clock, whoever reads them.

The adapter lives here because only the service's composition knows both
sides; the gameplay plane does not import the site's API.

===========================================================================
*/
package main

import (
	"opensro.online/server/internal/agent/publicstats"
	"opensro.online/server/internal/game/action"
)

/*
================
classicMenuRanks

The menu's ranking source over the public stats service.
================
*/
type classicMenuRanks struct {
	service *publicstats.Service
}

/*
================
classicMenuRanks.Players
================
*/
func (r classicMenuRanks) Players(board string) ([]action.RankedPlayer, error) {
	rows, err := r.service.PlayerBoard(board)
	if err != nil {
		return nil, err
	}
	players := make([]action.RankedPlayer, len(rows))
	for index, row := range rows {
		players[index] = action.RankedPlayer{
			Rank: row.Rank, Name: row.Name, Guild: row.Guild, Level: row.Level, ExpPercent: row.ExpPercent,
			GearPoints: row.Gear.Points, UniqueKills: row.UniqueKills, JobLevel: int(row.JobLevel), JobExp: int64(row.JobExp),
		}
	}
	return players, nil
}

/*
================
classicMenuRanks.Guilds
================
*/
func (r classicMenuRanks) Guilds() ([]action.RankedGuild, error) {
	rows := r.service.GuildBoard()
	guilds := make([]action.RankedGuild, len(rows))
	for index, row := range rows {
		guilds[index] = action.RankedGuild{Rank: row.Rank, Name: row.Name, Level: row.Level, Members: row.Members, Master: row.Master}
	}
	return guilds, nil
}

/*
================
wireClassicMenuRanks

Gives the menu its rankings. The service need not be listening: the menu
reads it in process, also on a shard whose site API is switched off.
================
*/
func wireClassicMenuRanks(items *action.Runtime, service *publicstats.Service) {
	if items == nil || service == nil {
		return
	}
	items.ClassicMenuRanks = classicMenuRanks{service: service}
}
