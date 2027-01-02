package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSpaced(t *testing.T) {
	t.Parallel()

	for text, said := range map[string]string{
		"":                       "",
		"order 12 is kept":       "order 12 is kept",
		"سفارش ثبت شد":           "سفارش ثبت شد",
		"[main] سفارش ۱۲ ثبت شد": "[main] سفارش \u200f۱۲\u200f ثبت شد",
		"شمارهٔ 7":               "شمارهٔ \u200f7",
		"7 سفارش":                "7 سفارش",
		"سفارش 12 items":         "سفارش \u200f12 items",
		"order 12 ثبت شد":        "order 12 ثبت شد",
		"ساعت ۱۲:۳۰ رسید":        "ساعت \u200f۱۲:۳۰\u200f رسید",
		"سفارش\n12 سفارش":        "سفارش\n12 سفارش",
		"گزارش ژانویهٔ ۲۰۲۷.pdf": "گزارش ژانویهٔ \u200f۲۰۲۷.pdf",
		"سفارش ۱۲ ثبت\nسفارش ۱۳ ثبت\n": "سفارش \u200f۱۲\u200f ثبت\nسفارش \u200f۱۳\u200f ثبت\n",
	} {
		assert.Equal(t, said, spaced(text), text)
	}
}

func TestFromTheRight(t *testing.T) {
	t.Parallel()

	for text, right := range map[string]bool{"سلام!": true, "«سلام» world": true, "۱۲ کتاب": true, "שלום": true, "Hello سلام": false, "12 books": false, "!…": false, "": false} {
		assert.Equal(t, right, fromTheRight(text), text)
	}
}
