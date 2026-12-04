package sqlite

func (Store) CommunityProfileSourceV1() string { return "profile_community_v1" }
func CommunitySchema() []string {
	return []string{`CREATE VIEW profile_community_v1 AS SELECT uuid,doc_json -> '$.uid' AS uid_json,doc_json -> '$.username' AS username_json,doc_json -> '$.userNickname' AS nickname_json,doc_json -> '$.avatar' AS avatar_json FROM profiles`}
}
