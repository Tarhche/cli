package app

import (
	"strings"
	"unicode"
)

// drawn is text as it is to be drawn where it stays on the left, whatever is
// written in it.
func drawn(text string) string {
	if !oneFace {
		return text
	}

	return spaced(text)
}

// spaced is text whose numbers keep their distance from the words beside them
// that are read from the right. In a line that starts on the left, FluidUI
// puts the space between the two at the other end of the words when one face
// draws them all. A mark that is read from the right as well, and takes no
// room, keeps it where it is.
func spaced(text string) string {
	const mark = '\u200f'

	signs := []rune(text)
	after := make([]bool, len(signs)+1)

	for i := len(signs) - 1; i >= 0; i-- {
		after[i] = among(signs[i], after[i+1])
	}

	var said strings.Builder

	before := false

	for i, sign := range signs {
		if before {
			was := signs[i-1]

			if unicode.IsSpace(was) && unicode.IsDigit(sign) || unicode.IsDigit(was) && unicode.IsSpace(sign) && after[i] {
				said.WriteRune(mark)
			}
		}

		said.WriteRune(sign)
		before = among(sign, before)
	}

	return said.String()
}

// among reports whether a sign is among words that are read from the right:
// one of their letters, or no letter at all where the last one was, in the
// same line.
func among(sign rune, was bool) bool {
	switch {
	case sign == '\n':
		return false
	case unicode.IsLetter(sign):
		return rightward(sign)
	default:
		return was
	}
}

// fromTheRight reports whether the first letter of text is of a script that
// is written from the right.
func fromTheRight(text string) bool {
	first := strings.IndexFunc(text, unicode.IsLetter)
	if first < 0 {
		return false
	}

	return rightward([]rune(text[first:])[0])
}

// rightward reports whether a letter is of a script that is written from the
// right.
func rightward(letter rune) bool {
	return unicode.In(letter, unicode.Arabic, unicode.Hebrew, unicode.Syriac, unicode.Thaana, unicode.Nko)
}
