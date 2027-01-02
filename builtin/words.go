package builtin

import (
	"math/rand/v2"
	"strings"
)

const (
	onsets = "b,br,c,d,dr,f,g,h,j,k,l,m,n,p,r,s,st,t,tr,v,w,z"
	vowels = "a,e,i,o,u,ai,ea,ia,io"
	codas  = ",,,l,n,r,s,m"
)

// word returns an invented three-syllable word.
func word(random *rand.Rand) string {
	var text strings.Builder

	for range 3 {
		text.WriteString(choose(random, onsets))
		text.WriteString(choose(random, vowels))
	}

	text.WriteString(choose(random, codas))

	return text.String()
}

func choose(random *rand.Rand, list string) string {
	parts := strings.Split(list, ",")

	return parts[random.IntN(len(parts))]
}

func title(text string) string {
	return strings.ToUpper(text[:1]) + text[1:]
}
