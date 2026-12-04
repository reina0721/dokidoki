// This independent operator seeds and observes one disposable Mongo edition.
// The SQLite release and its acceptance test do not import the native driver.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func main() {
	if run() != nil {
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 || !regexp.MustCompile(`^edition_[0-9a-f]{32}$`).MatchString(os.Getenv("EDITION_DATABASE")) {
		return errors.New("invalid disposable database")
	}
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	client, err := mongo.Connect(options.Client().ApplyURI(os.Getenv("EDITION_MONGO_URI")).SetServerSelectionTimeout(4 * time.Second))
	if err != nil {
		return err
	}
	defer client.Disconnect(ctx)
	db := client.Database(os.Getenv("EDITION_DATABASE"))
	switch os.Args[1] {
	case "drop":
		return db.Drop(ctx)
	case "seed":
		if _, err := db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": "Member", "uid": int64(7), "token": os.Getenv("EDITION_TOKEN"), "email": "edition@fixture.test", "emailLowerCase": "edition@fixture.test"}); err != nil {
			return err
		}
		if _, err := db.Collection("favorites").InsertOne(ctx, bson.M{"_id": "legacy", "favoritesId": int64(22), "creator": int64(8), "favoritesTitle": "hidden"}); err != nil {
			return err
		}
		return db.RunCommand(ctx, bson.D{{Key: "collMod", Value: "favorites"}, {Key: "validator", Value: bson.M{"favoritesTitle": bson.M{"$ne": "abort"}}}}).Err()
	case "state":
		var counter struct {
			Value int64 `bson:"sequenceValue"`
		}
		err := db.Collection("sequence-values").FindOne(ctx, bson.M{"_id": "favorites"}).Decode(&counter)
		if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
			return err
		}
		cur, err := db.Collection("favorites").Find(ctx, bson.M{"creator": 7}, options.Find().SetSort(bson.D{{Key: "favoritesId", Value: 1}}))
		if err != nil {
			return err
		}
		defer cur.Close(ctx)
		type row struct {
			ID     bson.ObjectID `bson:"_id"`
			Number int64         `bson:"favoritesId"`
			Title  string        `bson:"favoritesTitle"`
			At     int64         `bson:"favoritesCreateDateTime"`
		}
		var rows []row
		if err := cur.All(ctx, &rows); err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(struct {
			Counter int64
			Rows    []row
		}{counter.Value, rows})
	default:
		return errors.New("invalid witness action")
	}
}
