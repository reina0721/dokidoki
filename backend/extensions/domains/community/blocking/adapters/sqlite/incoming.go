package sqlite

type IncomingSource interface{ IncomingBlockSourceV1() string }
type incomingSource struct{}

func (incomingSource) IncomingBlockSourceV1() string              { return "block_incoming_v1" }
func BindIncoming(db Database) (result IncomingSource, err error) { return incomingSource{}, nil }
func RegisterIncoming(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "blocking-incoming-v1", Version: 1, Statements: []string{"CREATE VIEW block_incoming_v1 AS SELECT owner_uuid,value AS target_uuid FROM block_rules WHERE kind='block'"}})
}
