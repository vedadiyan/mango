package codec

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/vedadiyan/mango/internal/hack"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type (
	IDField struct {
		Id bson.ObjectID `bson:",opaque"`
	}
	TestStruct struct {
		IDField
		Name     string
		UserName string
		Time     time.Time `bson:",opaque"`
	}
)

func (x *TestStruct) Test() {
	x.Name = "ok"
}

func (x *TestStruct) Test2() {
	x.UserName = "ok"
}

func TestAutoInliner(t *testing.T) {
	typ, _ := hack.Rewrite(reflect.TypeFor[TestStruct](), 0)
	sample := TestStruct{
		Name:     "Pouya",
		UserName: "VPouya",
		Id:       bson.NewObjectID(),
		Time:     time.Now(),
	}

	value := convert(&sample, typ).Interface()

	out, err := bson.MarshalExtJSON(value, true, true)
	if err != nil {
		t.FailNow()
	}

	back := reflect.New(typ).Interface()

	if err := bson.UnmarshalExtJSON(out, true, back); err != nil {
		t.FailNow()
	}

	back2 := convert(back, reflect.TypeFor[TestStruct]()).Interface()

	_ = back2
	fmt.Println(string(out))

	if !reflect.DeepEqual(sample, value) {
		t.FailNow()
	}
}

type TestRegistryName struct {
	Name string `bson:"name"`
}

type TestRegistryType struct {
	Type string `bson:"type"`
}

// TestCodec decodes a document from a live MongoDB through a registered
// codec. It runs only when MANGO_TEST_MONGO_URI is set, for example
// MANGO_TEST_MONGO_URI=mongodb://localhost:27017.
func TestCodec(t *testing.T) {
	uri := os.Getenv("MANGO_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("MANGO_TEST_MONGO_URI not set")
	}
	r := bson.NewRegistry()
	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetRegistry(r))
	if err != nil {
		t.FailNow()
	}

	db := client.Database("test")
	col := db.Collection("test")
	query, err := col.Find(context.TODO(), bson.M{})
	if err != nil {
		t.FailNow()
	}

	type output struct {
		TestRegistryName
		Recursive struct {
			Recursive *output
		}
		TestRegistryType
	}

	var val output

	if err := RegisterCodec[output](r, WithCircRefHandle()); err != nil {
		t.FailNow()
	}

	query.Next(context.TODO())
	if err := query.Decode(&val); err != nil {
		t.Log(err)
		t.FailNow()
	}
	c := 10
	_ = c
}
