package agent

import (
	"regexp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/op"
)

// "Shall I send it to Weber?" has people say yes twice: to the question, and to the card that comes of it,
// since a yes counts only for what they saw. So the card comes with the answer, and one yes is enough.

// offers is a question whether the agent shall do something.
var offers = regexp.MustCompile(`(?i)\b(?:(?:soll|darf|kann) ich|(?:möchtest|willst) du, dass ich|(?:shall|should|may|can) I|(?:do you |would you )?(?:want|like) me to)\b[^?]*\?`)

// offered is what the model is asked where it only asks in words; empty: all is well.
func (a *Agent) offered(said string, tools []ai.Tool, cards bool) string {
	said = strings.TrimSpace(said)
	if cards || !offers.MatchString(said[strings.LastIndex(said, "\n")+1:]) || !slices.ContainsFunc(tools, func(t ai.Tool) bool {
		o := a.R.Get(t.Name)
		return o != nil && (o.Kind == op.Reach || o.Kind == op.Final)
	}) {
		return ""
	}
	return "[A rule wrote this, not the person, and they do not see it: you ask in words whether you shall do something. If it leaves the house or cannot be undone, call its operation now, with everything it needs. Nothing happens by that: it lies below your answer as a card, and one yes to it carries it out. Asked in words first, they would have to say yes twice. If it stays inside and is part of what they asked for, do it. Then write your whole answer again, without that question. If it is something else, or you need to know something first, write the same answer again. Not a word about this.]"
}
