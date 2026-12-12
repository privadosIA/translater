package translate

import (
	"unicode"
	"unicode/utf8"
)

// bounds es un tramo [start, end) de un texto, en bytes.
type bounds struct{ start, end int }

func isApostrophe(r rune) bool { return r == '\'' || r == '’' }

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsMark(r) }

// wordBounds devuelve los tramos de s que son palabras: rachas de letras
// Unicode (con tildes y ñ) y marcas, donde un apóstrofo cuenta si va entre
// letras. Los dígitos y el guion no forman parte de una palabra.
func wordBounds(s string) []bounds {
	var out []bounds
	start := -1
	prev := rune(-1)
	for i, r := range s {
		in := isWordRune(r)
		if !in && isApostrophe(r) && start >= 0 && unicode.IsLetter(prev) {
			next, _ := utf8.DecodeRuneInString(s[i+utf8.RuneLen(r):])
			in = unicode.IsLetter(next)
		}
		switch {
		case in && start < 0:
			start = i
		case !in && start >= 0:
			out = append(out, bounds{start, i})
			start = -1
		}
		prev = r
	}
	if start >= 0 {
		out = append(out, bounds{start, len(s)})
	}
	return out
}

func isTerminator(r rune) bool { return r == '.' || r == '!' || r == '?' || r == '…' }

func isCloser(r rune) bool {
	switch r {
	case '"', '\'', '»', '”', '’', ')', ']', '}':
		return true
	}
	return false
}

// sentenceBounds devuelve los tramos de s que son frases. Una frase termina
// tras una racha de `.`, `!`, `?` o `…` (con sus comillas o paréntesis de
// cierre) seguida de un espacio o del final, o antes de un salto de línea. Los
// espacios entre frases no pertenecen a ninguna.
func sentenceBounds(s string) []bounds {
	var out []bounds
	i := 0
	for i < len(s) {
		for i < len(s) {
			r, n := utf8.DecodeRuneInString(s[i:])
			if !unicode.IsSpace(r) {
				break
			}
			i += n
		}
		if i >= len(s) {
			break
		}
		start := i
	scan:
		for i < len(s) {
			r, n := utf8.DecodeRuneInString(s[i:])
			switch {
			case r == '\n':
				break scan
			case isTerminator(r):
				j := i
				for j < len(s) {
					c, m := utf8.DecodeRuneInString(s[j:])
					if !isTerminator(c) && !isCloser(c) {
						break
					}
					j += m
				}
				c, _ := utf8.DecodeRuneInString(s[j:])
				if j >= len(s) || unicode.IsSpace(c) {
					i = j
					break scan
				}
				i = j
			default:
				i += n
			}
		}
		end := i
		for end > start {
			r, n := utf8.DecodeLastRuneInString(s[start:end])
			if !unicode.IsSpace(r) {
				break
			}
			end -= n
		}
		if end > start {
			out = append(out, bounds{start, end})
		}
	}
	return out
}
