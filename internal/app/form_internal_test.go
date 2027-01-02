package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNumbersIn(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []uint{80, 8080, 443}, numbersIn("80, 8080  443"))
	assert.Empty(t, numbersIn("none"))
	assert.Empty(t, numbersIn("99999999"), "no port is as large")
	assert.InDelta(t, 2.5, numberIn(" 2.5 "), 0)
	assert.Zero(t, numberIn("-1"))
	assert.Zero(t, numberIn("many"))
}

func TestWordsIn(t *testing.T) {
	t.Parallel()

	for line, want := range map[string][]string{
		"":                        nil,
		"  ls   -la  ":            {"ls", "-la"},
		`sh -c "echo hi; exit"`:   {"sh", "-c", "echo hi; exit"},
		`echo 'a "b" \n'`:         {"echo", `a "b" \n`},
		`touch my\ file ""`:       {"touch", "my file", ""},
		`say "a \"quoted\" word"`: {"say", `a "quoted" word`},
		`end\`:                    {`end\`},
	} {
		assert.Equal(t, want, wordsIn(line), line)
	}

	assert.Equal(t, []string{"A=1", "B=2"}, linesIn(" A=1 \n\n B=2\n"))
}
