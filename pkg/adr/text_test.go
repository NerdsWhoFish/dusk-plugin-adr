package adr

import "testing"

func TestPluralTakesTheNounWithIt(t *testing.T) {
	tests := []struct {
		count int
		thing string
		want  string
	}{
		{count: 1, thing: "entity", want: "1 entity"},
		{count: 2, thing: "entity", want: "2 entities"},
		{count: 1, thing: "record", want: "1 record"},
		{count: 0, thing: "record", want: "0 records"},
		{count: 46, thing: "record", want: "46 records"},
		{count: 3, thing: "rule", want: "3 rules"},
		{count: 2, thing: "number", want: "2 numbers"},
		{count: 2, thing: "time", want: "2 times"},
		{count: 2, thing: "thing", want: "2 things"},
		// A vowel in front of the y keeps it, and a sibilant takes es.
		{count: 2, thing: "day", want: "2 days"},
		{count: 2, thing: "index", want: "2 indexes"},
		{count: 2, thing: "class", want: "2 classes"},
		{count: 2, thing: "batch", want: "2 batches"},
	}

	for _, test := range tests {
		t.Run(test.want, func(t *testing.T) {
			if got := Plural(test.count, test.thing); got != test.want {
				t.Errorf("counted %q, want %q", got, test.want)
			}
		})
	}
}
