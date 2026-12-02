package nlp_test

import (
	"testing"

	"github.com/tguidoux/newspaper4k-go/internal/nlp"
)

// Regression for tguidoux/newspaper4k-go#86: these inputs used to reach the
// sugarme tokenizer's log.Fatalf and kill the process.
func TestTokenizeInvalidUTF8(t *testing.T) {
	sw, err := nlp.NewStopWords("en")
	if err != nil {
		t.Fatal(err)
	}
	inputs := []string{
		"\xcc\u0302", // fuzzer-found crasher: invalid UTF-8 + combining mark
		"\xc3\xcc ",  // fuzzer-found crasher
		"\xf6\xccf",  // fuzzer-found crasher
		"Hello world",
		"caf\u00e9 \u0301",
	}
	for _, in := range inputs {
		tokens := sw.Tokenize(in)
		if tokens == nil {
			t.Errorf("input %q: nil tokens", in)
		}
	}
}
