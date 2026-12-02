package nlp

import (
	"testing"
)

// FuzzTokenize hunts for inputs where the sugarme tokenizer log.Fatalf's
// (tguidoux/newspaper4k-go#86): the fuzzer subprocess dies and reports the input.
func FuzzTokenize(f *testing.F) {
	seeds := []string{
		"Hello world",
		"caf\u00e9 \u0301",
		"\u0301\u0302",
		"word\x00",
		"\u0935\u0947 \u0e01\u0e33",
		"Kommersant \u2014 \u0440\u0443\u0441\u0441\u043a\u0438\u0439",
		"\uFB01\u0301 \u1FD3",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	sw, err := NewStopWords("en")
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, in string) {
		sw.Tokenize(in) //nolint:staticcheck // result unused on purpose
	})
}
