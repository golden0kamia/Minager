package runtime

import "time"

// FollowOpts : quelle portion de l'historique rejouer avant de suivre.
type FollowOpts struct {
	Since time.Time // si non nul : lignes depuis cet instant
	Tail  int       // sinon : n dernières lignes
}
