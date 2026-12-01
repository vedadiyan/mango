package driver_test

import (
	"context"
	"testing"

	"github.com/vedadiyan/mango/driver"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
)

// Resolved
// D1: any WithDatabase* option panics on a nil options builder.
// Connect does not contact the server, so no MongoDB is needed.
func TestD1_DatabaseOptionsPanic(t *testing.T) {
	c, err := driver.Connect("mongodb://localhost:27017")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Disconnect(context.Background())
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("Database with an option panicked: %v", p)
		}
	}()
	c.Database("test", driver.WithDatabaseReadConcern(readconcern.Majority()))
	c.Database("test") // no options
}
