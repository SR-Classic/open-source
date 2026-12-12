/*
===========================================================================

placeholder.go - live values in the text of a page

Port-only, not native. A line of a text page may hold placeholders, a name
in braces such as {CHRISTMAS_SNOW}. When a player opens the page the server
puts the value of that moment in its place, so a page reads "It is snowing
now" or "Next snowfall in 40 min" without anyone editing the table. The
client receives finished text and knows nothing of placeholders.

The names are a fixed list, checked when the tables are read: a misspelt
placeholder fails the start instead of reaching a player as braces. What a
name stands for is decided by the server's own state (action/classicmenu.go).

===========================================================================
*/

package classicmenu

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// The placeholders a page may hold.
const (
	// PlaceholderChristmasEnd is when the Christmas event ends.
	PlaceholderChristmasEnd = "CHRISTMAS_END"
	// PlaceholderChristmasSnow says whether it snows now and until when,
	// or when the next snowfall starts.
	PlaceholderChristmasSnow = "CHRISTMAS_SNOW"
	// PlaceholderChristmasKnights is when and where the next White Knights
	// land.
	PlaceholderChristmasKnights = "CHRISTMAS_KNIGHTS"
	// PlaceholderChristmasPrincess is when the next Princess Miyene lands.
	PlaceholderChristmasPrincess = "CHRISTMAS_PRINCESS"
)

// placeholders is the list above; Compile refuses any other name.
var placeholders = map[string]bool{
	PlaceholderChristmasEnd:      true,
	PlaceholderChristmasSnow:     true,
	PlaceholderChristmasKnights:  true,
	PlaceholderChristmasPrincess: true,
}

// MaxFilledRunes bounds one line after its placeholders are filled; a
// longer one is cut. The client accepts lines up to twice this.
const MaxFilledRunes = 300

// placeholderShape is a name in braces. A brace that opens anything else
// is plain text.
var placeholderShape = regexp.MustCompile(`\{([A-Z][A-Z0-9_]*)\}`)

/*
================
checkPlaceholders

The first placeholder of a text that is not in the list, as an error.
================
*/
func checkPlaceholders(file string, cols []string, text string) error {
	for _, match := range placeholderShape.FindAllStringSubmatch(text, -1) {
		if !placeholders[match[1]] {
			return fmt.Errorf("classicmenu: %s row %q: {%s} is not a placeholder this server knows", file, strings.Join(cols, " "), match[1])
		}
	}
	return nil
}

/*
================
Fill

The lines with every placeholder replaced by its value of the moment.
value answers one name; it is asked once per name and page. Lines without
a placeholder are returned as they are. A filled line is cut to
MaxFilledRunes and never holds a control character, whatever a value is.
================
*/
func Fill(lines []Line, value func(name string) string) []Line {
	filled := make([]Line, len(lines))
	asked := map[string]string{}
	for index, line := range lines {
		filled[index] = line
		if !strings.Contains(line.Text, "{") {
			continue
		}
		text := placeholderShape.ReplaceAllStringFunc(line.Text, func(token string) string {
			name := token[1 : len(token)-1]
			if !placeholders[name] {
				return token
			}
			answer, known := asked[name]
			if !known {
				answer = value(name)
				asked[name] = answer
			}
			return answer
		})
		text = strings.Map(func(r rune) rune {
			if r < 0x20 || r == 0x7f {
				return ' '
			}
			return r
		}, text)
		if utf8.RuneCountInString(text) > MaxFilledRunes {
			text = string([]rune(text)[:MaxFilledRunes])
		}
		filled[index].Text = text
	}
	return filled
}
