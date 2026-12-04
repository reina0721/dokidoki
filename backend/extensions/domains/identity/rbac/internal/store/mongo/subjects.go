package store

import (
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func accountFilter(subject Subject) bson.M {
	if subject.UID != nil {
		if subject.UUID != "" || *subject.UID < 0 || *subject.UID > 1<<53-1 {
			return nil
		}
		return bson.M{"uid": *subject.UID}
	}
	if subject.UUID == "" {
		return nil
	}
	return bson.M{"UUID": subject.UUID}
}

func roleSource(source RoleSource, subject Subject, fields bson.D) (string, mongo.Pipeline, bool) {
	filter := accountFilter(subject)
	if filter == nil {
		return "", nil, false
	}
	return source.RoleMembershipSourceV1(), mongo.Pipeline{
		{{Key: "$match", Value: filter}},
		{{Key: "$project", Value: fields}},
	}, true
}
