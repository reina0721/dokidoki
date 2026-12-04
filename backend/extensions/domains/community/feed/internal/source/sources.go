package source

import (
	"errors"
	"math"
	"regexp"
)

type Videos interface{ FeedVideoSourceV1() string }
type Profiles interface{ CommunityProfileSourceV1() string }
type Names struct{ Videos, Profiles string }

var name = regexp.MustCompile("^[a-z][a-z0-9_]{0,62}$")

func Bind(v Videos, p Profiles) (Names, error) {
	if v == nil || p == nil {
		return Names{}, errors.New("missing feed projection")
	}
	n := Names{Videos: v.FeedVideoSourceV1(), Profiles: p.CommunityProfileSourceV1()}
	if !name.MatchString(n.Videos) || !name.MatchString(n.Profiles) {
		return Names{}, errors.New("invalid feed projection name")
	}
	return n, nil
}

func Offset(page, size int64) (int64, error) {
	if page <= 0 || size <= 0 || page-1 > math.MaxInt64/size {
		return 0, errors.New("invalid feed page")
	}
	return (page - 1) * size, nil
}
