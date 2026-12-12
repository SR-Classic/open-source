/*
===========================================================================

staff.go - the staff accounts, whose characters never win a Server First

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS).
achievementstaffdata.txt lists accounts by their login name. Everything
of the achievements works for their characters as for every player's,
except that none of them is ever the first on the server to finish a
goal (firsts.go). GM characters are left out anyway (Character
.GMPrivilege), whatever account they belong to.

A login is one account however its letters are cased
(domain.FoldAccountID, the account store's own folding), so the table is
kept folded.

===========================================================================
*/

package achievements

import (
	"fmt"
	"strings"

	"opensro.online/server/internal/domain"
)

// StaffTableFile is the staff table in the text data directory.
const StaffTableFile = "achievementstaffdata.txt"

// The cells of a staff row.
const (
	staffService = iota
	staffAccount
	staffColumns
)

/*
================
Staff

The staff accounts, by folded login name. A nil Staff holds nobody.
================
*/
type Staff map[string]bool

/*
================
CompileStaff

The staff accounts of the table's decoded rows. Rows whose service cell is
not 1 are left out; every other row must name one valid login, once.
================
*/
func CompileStaff(rows [][]string) (Staff, error) {
	staff := Staff{}
	for _, cols := range rows {
		if !inService(cols) {
			continue
		}
		if len(cols) != staffColumns {
			return nil, fmt.Errorf("achievements: %s row %q has %d cells, needs %d", StaffTableFile, strings.Join(cols, " "), len(cols), staffColumns)
		}
		account := strings.TrimSpace(cols[staffAccount])
		if !domain.AccountIDValid(account) {
			return nil, fmt.Errorf("achievements: %s row %q: %q is no account login", StaffTableFile, strings.Join(cols, " "), cols[staffAccount])
		}
		folded := domain.FoldAccountID(account)
		if staff[folded] {
			return nil, fmt.Errorf("achievements: %s names the account %q twice", StaffTableFile, account)
		}
		staff[folded] = true
	}
	return staff, nil
}

/*
================
Staff.Has

Whether account is a staff account.
================
*/
func (s Staff) Has(account string) bool {
	return account != "" && s[domain.FoldAccountID(account)]
}
