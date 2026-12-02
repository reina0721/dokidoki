package naming

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"
)

func Avatar(uid int64) string       { return "avatar-" + strconv.FormatInt(uid, 10) }
func VideoCover(uid int64) string   { return "video-cover-" + strconv.FormatInt(uid, 10) }
func GroupCover(uuid string) string { return "feed-group-cover-" + uuid }

func Name(prefix string, now time.Time) string {
	var nonce [16]byte
	rand.Read(nonce[:])
	return fmt.Sprintf("%s-%s-%d", prefix, hex.EncodeToString(nonce[:]), now.UnixMilli())
}
