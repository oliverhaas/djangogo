package admin

import (
	"fmt"
	"strings"
)

// quoteChars are the characters that Quote escapes, Django's QUOTE_MAP.
const quoteChars = "\":/_#?;@&=+$,[]<>%\n\\"

// quoteReplacer escapes each of quoteChars as "_" and its two hexadecimal
// digits, and unquoteReplacer undoes it.
var quoteReplacer, unquoteReplacer = func() (*strings.Replacer, *strings.Replacer) {
	quote := make([]string, 0, 2*len(quoteChars))
	unquote := make([]string, 0, 2*len(quoteChars))
	for _, c := range quoteChars {
		escaped := fmt.Sprintf("_%02X", c)
		quote = append(quote, string(c), escaped)
		unquote = append(unquote, escaped, string(c))
	}
	return strings.NewReplacer(quote...), strings.NewReplacer(unquote...)
}()

// Quote escapes the characters of a primary key that would confuse the admin
// URLs, such as "/", "_" and ":", as "_" and two hexadecimal digits:
// "123/history" becomes "123_2Fhistory". Unlike percent-encoding, a browser
// does not undo it. It is Django's django.contrib.admin.utils.quote.
func Quote(s string) string { return quoteReplacer.Replace(s) }

// Unquote undoes Quote, Django's django.contrib.admin.utils.unquote.
func Unquote(s string) string { return unquoteReplacer.Replace(s) }

// pkText returns a primary key as text, Python's str(pk).
func pkText(pk any) string {
	if pk == nil {
		return "None"
	}
	return fmt.Sprint(pk)
}

// quotePK returns a primary key as a URL argument, Django's quote(obj.pk).
func quotePK(pk any) string { return Quote(pkText(pk)) }
