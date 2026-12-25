package app

import (
	"context"
	"strings"

	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// routines are the standing orders people give the agent. What someone ordered, and what came of it,
// is nobody else's to read or take back in the log.
func (k *Kit) routines() {
	k.Agent.Routines(k.Desk, k.Jobs)
	may := k.App.MayAct
	k.App.MayAct = func(ctx context.Context, e store.Entry) bool {
		if strings.HasPrefix(e.Ref, "routine/") {
			return e.BySub == who.From(ctx).Sub
		}
		return may == nil || may(ctx, e)
	}
}
