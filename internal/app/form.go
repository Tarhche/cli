package app

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

// input is something to fill in, under its name, with what is said of it
// and what was refused of it below.
func input(name, hint string, control fluidui.Element, refused fluidui.Ref[string]) fluidui.Element {
	parts := []fluidui.Element{fluidui.Text(name).FontSize(13).Weight(500), control.Fluid().AccessibleName(name)}
	if len(hint) > 0 {
		parts = append(parts, quiet(hint).Fluid())
	}

	if refused != nil {
		parts = append(parts, refusal(refused))
	}

	return fluidui.FlexColumn(parts...).Gap(6).NoShrink().Fluid().MinWidth(fluidui.Px(0))
}

// refusal is what was refused of something filled in, while anything was.
func refusal(refused fluidui.Ref[string]) fluidui.Element {
	return fluidui.Text("").FontSize(sizeSmall).Tone(fluidui.ToneDestructive).Fluid().
		BindText(fluidui.Computed(refused, sentence)).
		BindVisible(fluidui.Computed(refused, func(why string) bool { return len(why) > 0 }))
}

// beside are inputs next to each other while there is room, under each
// other otherwise.
func beside(inputs ...fluidui.Element) fluidui.Element {
	for i := range inputs {
		inputs[i] = inputs[i].Basis(fluidui.Px(200)).Grow(1)
	}

	return fluidui.FlexRow(inputs...).Wrap().Gap(14).Fluid().NoShrink()
}

// toggled is something that is or is not, with what is said of it.
func toggled(name, hint string, on fluidui.Ref[bool]) fluidui.Element {
	said := []fluidui.Element{fluidui.Text(name).FontSize(13).Weight(500)}
	if len(hint) > 0 {
		said = append(said, quiet(hint).Fluid())
	}

	return fluidui.FlexRow(
		fluidui.Switch().BindChecked(on).AccessibleName(name).NoShrink(),
		fluidui.FlexColumn(said...).Gap(3).Grow(1).MinWidth(fluidui.Px(0)),
	).Gap(12).Fluid().NoShrink()
}

// picked is one of several, chosen from a list. What is chosen already is
// offered as it is when it is none of them.
func picked(options []fluidui.SelectOption, placeholder string, value fluidui.Ref[string]) fluidui.Element {
	chosen := value.Get()
	if len(chosen) > 0 && !slices.ContainsFunc(options, func(o fluidui.SelectOption) bool { return o.Value == chosen }) {
		options = append(slices.Clone(options), fluidui.SelectOption{Value: chosen, Label: chosen})
	}

	return fluidui.NewSelect(fluidui.SelectProps{Options: options, Placeholder: placeholder}).BindValue(value)
}

// words are options that are called what they are.
func words(values ...string) []fluidui.SelectOption {
	options := make([]fluidui.SelectOption, len(values))
	for i, value := range values {
		options[i] = fluidui.SelectOption{Value: value, Label: value}
	}

	return options
}

// option is one of a few things to choose between.
type option struct {
	value string
	text  string
}

// choice is one of a few, all of them shown.
func choice(value *fluidui.Property[string], options ...option) fluidui.Element {
	items := make([]fluidui.TabItem, len(options))
	for i, o := range options {
		items[i] = fluidui.TabItem{Value: o.value, Text: o.text}
	}

	return fluidui.FlexRow(
		fluidui.NewTabs(fluidui.TabsProps{Items: items, Value: value.Get(), OnChange: value.Set}).NoShrink(),
	).Fluid().NoShrink()
}

// formWidth is how wide a form is at most.
const formWidth = 760

// formPage is a page that asks for something to make: what is asked for,
// why it could not be made, and what makes it.
func formPage(s scope, title, description, failed, yes string, try *attempt, send func(), parts ...fluidui.Element) fluidui.Element {
	parts = append(parts,
		failureLine(failed, try.failure),
		foot(button("Cancel", noIcon, fluidui.Outline, s.goBack), try.button(yes, noIcon, fluidui.Default, send)),
	)

	return fluidui.NewFlex(filling(), headerBack(s, title, description), scrolling(
		column(14, parts...).NoShrink().MaxWidth(fluidui.Px(formWidth)),
	))
}

// offeredWords are words to press rather than type.
func offeredWords(offered []string, chosen *fluidui.Property[string]) fluidui.Element {
	buttons := make([]fluidui.Element, len(offered))
	for i, text := range offered {
		buttons[i] = fluidui.Button(text).Variant(fluidui.Outline).OnClick(func() { chosen.Set(text) })
	}

	return fluidui.FlexRow(buttons...).Wrap().Gap(8).Fluid().NoShrink()
}

// beneath names the field of a form the API's fields are said beside: each
// its own, and whatever is in it.
type beneath []struct{ path, own string }

// own is the form's name of a field of the API, nothing when it has none.
func (b beneath) own(field string) string {
	for _, known := range b {
		if field == known.path || strings.HasPrefix(field, known.path+".") {
			return known.own
		}
	}

	return ""
}

// numbersIn are the whole numbers in a text, whatever is between them.
func numbersIn(text string) []uint {
	numbers := []uint{}

	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsDigit(r) }) {
		if number, err := strconv.ParseUint(word, 10, 16); err == nil {
			numbers = append(numbers, uint(number))
		}
	}

	return numbers
}

// numberIn is the number a text says, 0 when it says none.
func numberIn(text string) float64 {
	number, err := strconv.ParseFloat(trimmed(text), 64)
	if err != nil || number < 0 {
		return 0
	}

	return number
}

// linesIn are the lines of a text that say anything.
func linesIn(text string) []string {
	var lines []string

	for line := range strings.SplitSeq(text, "\n") {
		if line = trimmed(line); len(line) > 0 {
			lines = append(lines, line)
		}
	}

	return lines
}

// wordsIn are the words of a command line, as a shell splits them: on
// spaces, but for what is quoted, and a backslash keeps what follows it as
// it is.
func wordsIn(line string) []string {
	var (
		words   []string
		word    strings.Builder
		quote   rune
		escaped bool
		started bool
	)

	for _, r := range line {
		switch {
		case escaped:
			word.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			escaped, started = true, true
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '\'' || r == '"':
			quote, started = r, true
		case unicode.IsSpace(r):
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteRune(r)
			started = true
		}
	}

	if escaped {
		word.WriteRune('\\')
	}

	if started {
		words = append(words, word.String())
	}

	return words
}
