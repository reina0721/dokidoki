package naming

import (
	"encoding/hex"
	"fmt"
	"io"
	"strconv"
	"time"
)

func Avatar(uid int64) string       { return "avatar-" + strconv.FormatInt(uid, 10) }
func VideoCover(uid int64) string   { return "video-cover-" + strconv.FormatInt(uid, 10) }
func GroupCover(uuid string) string { return "feed-group-cover-" + uuid }

func Name(prefix string, now time.Time, random io.Reader) (string, error) {
	var nonce [16]byte
	if _, err := io.ReadFull(random, nonce[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%s-%d", prefix, hex.EncodeToString(nonce[:]), now.UnixMilli()), nil
}
