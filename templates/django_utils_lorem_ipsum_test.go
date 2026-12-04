package templates

import (
	"slices"
	"strings"
	"testing"
	"unicode"
)

// The generator of django.utils.lorem_ipsum is the one behind the lorem tag.
// Django's tests patch random.randint, random.sample and random.choice;
// patchLorem fixes the functions the generator draws through instead.

// loremPatch holds what the random functions of the lorem ipsum generator
// return while patched. A zero field leaves its function random.
type loremPatch struct {
	randint int
	sample  []string
	choice  string
}

// loremCalls counts the calls of the patched random functions.
type loremCalls struct{ randint, sample, choice int }

// patchLorem replaces the random functions of the lorem ipsum generator for
// the rest of the test, as Django's mock.patch does, and counts their calls.
func patchLorem(t *testing.T, p loremPatch) *loremCalls {
	t.Helper()
	calls := &loremCalls{}
	randint, sample, choice := loremRandint, loremSample, loremChoice
	t.Cleanup(func() { loremRandint, loremSample, loremChoice = randint, sample, choice })
	loremRandint = func(a, b int) int {
		calls.randint++
		if p.randint != 0 {
			return p.randint
		}
		return randint(a, b)
	}
	loremSample = func(population []string, k int) []string {
		calls.sample++
		if p.sample != nil {
			return slices.Clone(p.sample)
		}
		return sample(population, k)
	}
	loremChoice = func(s string) string {
		calls.choice++
		if p.choice != "" {
			return p.choice
		}
		return choice(s)
	}
	return calls
}

// Ported from Django: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_negative_words
func TestLoremIpsumNegativeWords(t *testing.T) {
	want := "lorem ipsum dolor sit amet consectetur adipisicing elit sed do eiusmod tempor incididunt ut"
	if got := loremWordsText(-5, true); got != want {
		t.Errorf("words(-5) = %q, want %q", got, want)
	}
}

// Ported from Django: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_same_or_less_common_words
func TestLoremIpsumSameOrLessCommonWords(t *testing.T) {
	want := "lorem ipsum dolor sit amet consectetur adipisicing"
	if got := loremWordsText(7, true); got != want {
		t.Errorf("words(7) = %q, want %q", got, want)
	}
}

// Ported from Django: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_common_words_in_string
func TestLoremIpsumCommonWordsInString(t *testing.T) {
	prefix := "lorem ipsum dolor sit amet consectetur adipisicing elit sed " +
		"do eiusmod tempor incididunt ut labore et dolore magna aliqua"
	if got := loremWordsText(25, true); !strings.HasPrefix(got, prefix) {
		t.Errorf("words(25) = %q, want it to start with %q", got, prefix)
	}
}

// Ported from Django: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_more_words_than_common
func TestLoremIpsumMoreWordsThanCommon(t *testing.T) {
	if n := len(strings.Fields(loremWordsText(25, true))); n != 25 {
		t.Errorf("words(25) has %d words, want 25", n)
	}
}

// Ported from Django: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_common_large_number_of_words
func TestLoremIpsumCommonLargeNumberOfWords(t *testing.T) {
	if n := len(strings.Fields(loremWordsText(500, true))); n != 500 {
		t.Errorf("words(500) has %d words, want 500", n)
	}
}

// Ported from Django: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_not_common_words
func TestLoremIpsumNotCommonWords(t *testing.T) {
	patchLorem(t, loremPatch{sample: []string{"exercitationem", "perferendis"}})
	if got := loremWordsText(2, false); got != "exercitationem perferendis" {
		t.Errorf("words(2, common=False) = %q", got)
	}
}

// Ported from Django: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_sentence_starts_with_capital
func TestLoremIpsumSentenceStartsWithCapital(t *testing.T) {
	s := loremSentence()
	if first := []rune(s)[0]; !unicode.IsUpper(first) {
		t.Errorf("sentence() = %q, want a capital first letter", s)
	}
}

// Ported from Django: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_sentence
func TestLoremIpsumSentence(t *testing.T) {
	// Two sections of the two sampled words.
	calls := patchLorem(t, loremPatch{randint: 2, sample: []string{"exercitationem", "perferendis"}, choice: "?"})
	got := loremSentence()
	if calls.randint != 3 || calls.sample != 2 || calls.choice != 1 {
		t.Errorf("calls: randint %d, sample %d, choice %d, want 3, 2, 1", calls.randint, calls.sample, calls.choice)
	}
	if want := "Exercitationem perferendis, exercitationem perferendis?"; got != want {
		t.Errorf("sentence() = %q, want %q", got, want)
	}
}

// Ported from Django: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_sentence_ending
func TestLoremIpsumSentenceEnding(t *testing.T) {
	p := loremPatch{choice: "?"}
	patchLorem(t, p)
	if s := loremSentence(); !strings.HasSuffix(s, "?") {
		t.Errorf("sentence() = %q, want it to end with ?", s)
	}
	p.choice = "."
	patchLorem(t, p)
	if s := loremSentence(); !strings.HasSuffix(s, ".") {
		t.Errorf("sentence() = %q, want it to end with .", s)
	}
}

// Ported from Django: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_paragraph
func TestLoremIpsumParagraph(t *testing.T) {
	// Two sentences of two sections each.
	calls := patchLorem(t, loremPatch{randint: 2, sample: []string{"exercitationem", "perferendis"}, choice: "."})
	got := loremParagraph()
	if calls.randint != 7 {
		t.Errorf("randint called %d times, want 7", calls.randint)
	}
	want := "Exercitationem perferendis, exercitationem perferendis. " +
		"Exercitationem perferendis, exercitationem perferendis."
	if got != want {
		t.Errorf("paragraph() = %q, want %q", got, want)
	}
}

// Ported from Django: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_paragraphs_not_common
func TestLoremIpsumParagraphsNotCommon(t *testing.T) {
	// Two sentences of two sections each.
	calls := patchLorem(t, loremPatch{randint: 2, sample: []string{"exercitationem", "perferendis"}, choice: "."})
	got := loremParagraphs(1, false)
	want := []string{"Exercitationem perferendis, exercitationem perferendis. " +
		"Exercitationem perferendis, exercitationem perferendis."}
	if !slices.Equal(got, want) {
		t.Errorf("paragraphs(1, common=False) = %q, want %q", got, want)
	}
	if calls.randint != 7 {
		t.Errorf("randint called %d times, want 7", calls.randint)
	}
}

// Ported from Django: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_paragraphs
func TestLoremIpsumParagraphs(t *testing.T) {
	want := []string{"Lorem ipsum dolor sit amet, consectetur adipisicing elit, " +
		"sed do eiusmod tempor incididunt ut labore et dolore magna " +
		"aliqua. Ut enim ad minim veniam, quis nostrud exercitation " +
		"ullamco laboris nisi ut aliquip ex ea commodo consequat. " +
		"Duis aute irure dolor in reprehenderit in voluptate velit " +
		"esse cillum dolore eu fugiat nulla pariatur. Excepteur sint " +
		"occaecat cupidatat non proident, sunt in culpa qui officia " +
		"deserunt mollit anim id est laborum."}
	if got := loremParagraphs(1, true); !slices.Equal(got, want) {
		t.Errorf("paragraphs(1) = %q, want %q", got, want)
	}
}
