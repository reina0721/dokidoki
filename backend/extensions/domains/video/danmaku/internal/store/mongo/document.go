package persistence

// Message contains the fields accepted by the legacy danmaku collection.
type Message struct {
	VideoID  *float64 `bson:"videoId"`
	Time     *float64 `bson:"time"`
	Text     string   `bson:"text"`
	Color    string   `bson:"color"`
	FontSize string   `bson:"fontSize"`
	Mode     string   `bson:"mode"`
	Rainbow  *bool    `bson:"enableRainbow"`
}
type document struct {
	Message `bson:",inline"`
	UUID    string `bson:"UUID"`
	UID     int64  `bson:"uid"`
	Edited  int64  `bson:"editDateTime"`
	Version int    `bson:"__v"`
}
