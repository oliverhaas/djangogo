package templates

import (
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/flosch/pongo2/v6"
)

// loremCommonP is the standard lorem ipsum paragraph, Django's COMMON_P.
const loremCommonP = "Lorem ipsum dolor sit amet, consectetur adipisicing elit, sed do eiusmod " +
	"tempor incididunt ut labore et dolore magna aliqua. Ut enim ad minim " +
	"veniam, quis nostrud exercitation ullamco laboris nisi ut aliquip ex ea " +
	"commodo consequat. Duis aute irure dolor in reprehenderit in voluptate " +
	"velit esse cillum dolore eu fugiat nulla pariatur. Excepteur sint " +
	"occaecat cupidatat non proident, sunt in culpa qui officia deserunt " +
	"mollit anim id est laborum."

// loremCommonWords are the words the standard paragraph starts with, Django's
// COMMON_WORDS.
var loremCommonWords = []string{
	"lorem", "ipsum", "dolor", "sit", "amet", "consectetur", "adipisicing",
	"elit", "sed", "do", "eiusmod", "tempor", "incididunt", "ut", "labore",
	"et", "dolore", "magna", "aliqua",
}

// loremWords are the words random lorem ipsum text is made of, Django's WORDS.
var loremWords = []string{
	"exercitationem", "perferendis", "perspiciatis", "laborum",
	"eveniet", "sunt", "iure", "nam", "nobis", "eum", "cum", "officiis",
	"excepturi", "odio", "consectetur", "quasi", "aut", "quisquam",
	"vel", "eligendi", "itaque", "non", "odit", "tempore", "quaerat",
	"dignissimos", "facilis", "neque", "nihil", "expedita", "vitae",
	"vero", "ipsum", "nisi", "animi", "cumque", "pariatur", "velit",
	"modi", "natus", "iusto", "eaque", "sequi", "illo", "sed", "ex",
	"et", "voluptatibus", "tempora", "veritatis", "ratione", "assumenda",
	"incidunt", "nostrum", "placeat", "aliquid", "fuga", "provident",
	"praesentium", "rem", "necessitatibus", "suscipit", "adipisci",
	"quidem", "possimus", "voluptas", "debitis", "sint", "accusantium",
	"unde", "sapiente", "voluptate", "qui", "aspernatur", "laudantium",
	"soluta", "amet", "quo", "aliquam", "saepe", "culpa", "libero",
	"ipsa", "dicta", "reiciendis", "nesciunt", "doloribus", "autem",
	"impedit", "minima", "maiores", "repudiandae", "ipsam", "obcaecati",
	"ullam", "enim", "totam", "delectus", "ducimus", "quis",
	"voluptates", "dolores", "molestiae", "harum", "dolorem", "quia",
	"voluptatem", "molestias", "magni", "distinctio", "omnis", "illum",
	"dolorum", "voluptatum", "ea", "quas", "quam", "corporis", "quae",
	"blanditiis", "atque", "deserunt", "laboriosam", "earum",
	"consequuntur", "hic", "cupiditate", "quibusdam", "accusamus", "ut",
	"rerum", "error", "minus", "eius", "ab", "ad", "nemo", "fugit",
	"officia", "at", "in", "id", "quos", "reprehenderit", "numquam",
	"iste", "fugiat", "sit", "inventore", "beatae", "repellendus",
	"magnam", "recusandae", "quod", "explicabo", "doloremque", "aperiam",
	"consequatur", "asperiores", "commodi", "optio", "dolor", "labore",
	"temporibus", "repellat", "veniam", "architecto", "est", "esse",
	"mollitia", "nulla", "a", "similique", "eos", "alias", "dolore",
	"tenetur", "deleniti", "porro", "facere", "maxime", "corrupti",
}

// The generator draws its random numbers through these functions, the ones
// of Python's random module that Django's generator calls, so that tests
// can fix them as Django's tests patch the random module.
var (
	// loremRandint returns a random integer in [a, b], random.randint.
	loremRandint = func(a, b int) int { return a + rand.IntN(b-a+1) }
	// loremSample returns k different elements of population in random
	// order, random.sample.
	loremSample = func(population []string, k int) []string {
		out := make([]string, k)
		for i, j := range rand.Perm(len(population))[:k] {
			out[i] = population[j]
		}
		return out
	}
	// loremChoice returns a random character of the ASCII string s,
	// random.choice.
	loremChoice = func(s string) string {
		i := rand.IntN(len(s))
		return s[i : i+1]
	}
)

// loremSentence returns a random sentence: one to five comma-separated
// sections of three to twelve words, capitalized, ending in "." or "?",
// Django's lorem_ipsum.sentence.
func loremSentence() string {
	sections := make([]string, loremRandint(1, 5))
	for i := range sections {
		sections[i] = strings.Join(loremSample(loremWords, loremRandint(3, 12)), " ")
	}
	s := strings.Join(sections, ", ")
	return strings.ToUpper(s[:1]) + s[1:] + loremChoice("?.")
}

// loremParagraph returns one to four random sentences, Django's
// lorem_ipsum.paragraph.
func loremParagraph() string {
	sentences := make([]string, loremRandint(1, 4))
	for i := range sentences {
		sentences[i] = loremSentence()
	}
	return strings.Join(sentences, " ")
}

// loremParagraphs returns count paragraphs, of which the first is the
// standard one when common is set, Django's lorem_ipsum.paragraphs.
func loremParagraphs(count int, common bool) []string {
	paras := make([]string, 0, max(count, 0))
	for i := range max(count, 0) {
		if common && i == 0 {
			paras = append(paras, loremCommonP)
		} else {
			paras = append(paras, loremParagraph())
		}
	}
	return paras
}

// loremWordsText returns count words separated by spaces, Django's
// lorem_ipsum.words. With common set the first 19 are the standard ones. A
// count of less than 19 cuts the standard words like a Python slice, so a
// negative count drops words from the end.
func loremWordsText(count int, common bool) string {
	var list []string
	if common {
		list = append(list, loremCommonWords...)
	}
	if c := len(list); count > c {
		for count -= c; count > 0; {
			n := min(count, len(loremWords))
			count -= n
			list = append(list, loremSample(loremWords, n)...)
		}
	} else {
		if count < 0 {
			count = max(c+count, 0)
		}
		list = list[:count]
	}
	return strings.Join(list, " ")
}

// loremTagNode implements Django's {% lorem [count] [w|p|b] [random] %}:
// count words (w), HTML paragraphs (p) or plain-text paragraphs (b, the
// default) of lorem ipsum text. Without "random" the text starts with the
// standard lorem ipsum words. It replaces pongo2's tag, whose text and
// arguments differ from Django's.
type loremTagNode struct {
	count  pongo2.IEvaluator
	method string
	common bool
}

// Execute writes the text. A count that is not a number counts as 1.
func (n *loremTagNode) Execute(ctx *pongo2.ExecutionContext, w pongo2.TemplateWriter) *pongo2.Error {
	count := 1
	if n.count != nil {
		val, err := n.count.Evaluate(ctx)
		if err != nil {
			return err
		}
		if c, ok := loremCount(val); ok {
			count = c
		}
	}
	var out string
	if n.method == "w" {
		out = loremWordsText(count, n.common)
	} else {
		paras := loremParagraphs(count, n.common)
		if n.method == "p" {
			for i, p := range paras {
				paras[i] = "<p>" + p + "</p>"
			}
		}
		out = strings.Join(paras, "\n\n")
	}
	if _, err := w.WriteString(out); err != nil {
		return ctx.OrigError(err, nil)
	}
	return nil
}

// loremCount converts the count of {% lorem %} like Python's int().
func loremCount(val *pongo2.Value) (int, bool) {
	switch {
	case val.IsNil():
		return 0, false
	case val.IsBool():
		if val.Bool() {
			return 1, true
		}
		return 0, true
	case val.IsInteger():
		return val.Integer(), true
	case val.IsFloat():
		f := val.Float()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return int(f), true
	case val.IsString():
		c, err := strconv.Atoi(strings.TrimSpace(val.String()))
		return c, err == nil
	}
	return 0, false
}

// loremTagParser parses {% lorem [count] [w|p|b] [random] %} from the end,
// as Django does.
func loremTagParser(_ *pongo2.Parser, _ *pongo2.Token, args *pongo2.Parser) (pongo2.INodeTag, *pongo2.Error) {
	node := &loremTagNode{method: "b", common: true}
	end := args.Count()
	isWord := func(tok *pongo2.Token, words ...string) bool {
		return tok.Typ == pongo2.TokenIdentifier && slices.Contains(words, tok.Val)
	}
	if end > 0 && isWord(args.Get(end-1), "random") {
		node.common = false
		end--
	}
	if end > 0 && isWord(args.Get(end-1), "w", "p", "b") {
		node.method = args.Get(end - 1).Val
		end--
	}
	if end > 0 {
		expr, err := args.ParseExpression()
		if err != nil {
			return nil, err
		}
		node.count = expr
	}
	if args.Count()-args.Remaining() != end {
		return nil, args.Error("Incorrect format for 'lorem' tag", nil)
	}
	return node, nil
}
