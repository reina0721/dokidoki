package api

import "go.mongodb.org/mongo-driver/v2/mongo"

type ProfileProjection interface{ InvitationProfileProjection() mongo.Pipeline }
