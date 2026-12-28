// Copyright 2026 Pouya Vedadiyan. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package driver_test

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/vedadiyan/mango/driver"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/drivertest"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/xoptions"
)

// clientOptionCase is a client option and the field it must set.
type clientOptionCase struct {
	field string
	value any
	opt   driver.ClientOption
}

// sets returns the case that with(value) sets the field named field.
func sets[V any](field string, with func(V) driver.ClientOption, value V) clientOptionCase {
	return clientOptionCase{field, value, with(value)}
}

// TestClientOptions_SetTheirField checks that every client option sets the
// field of the driver's options that it is named after.
func TestClientOptions_SetTheirField(t *testing.T) {
	cases := []clientOptionCase{
		sets("AppName", driver.WithClientAppName, new("app")),
		sets("Auth", driver.WithClientAuth, &driver.Credential{Username: "u"}),
		sets("AutoEncryptionOptions", driver.WithClientAutoEncryptionOptions, options.AutoEncryption()),
		sets("ConnectTimeout", driver.WithClientConnectTimeout, new(time.Second)),
		sets("Compressors", driver.WithClientCompressors, []string{"zlib"}),
		sets[driver.ContextDialer]("Dialer", driver.WithClientDialer, &net.Dialer{}),
		sets("Direct", driver.WithClientDirect, new(true)),
		sets("DisableCertificateRevocationCheck", driver.WithClientDisableCertificateRevocationCheck, new(true)),
		sets("DisableOCSPEndpointCheck", driver.WithClientDisableOCSPEndpointCheck, new(true)),
		sets("DriverInfo", driver.WithClientDriverInfo, &driver.DriverInfo{Name: "mango"}),
		sets("HeartbeatInterval", driver.WithClientHeartbeatInterval, new(time.Second)),
		sets("Hosts", driver.WithClientHosts, []string{"a:1"}),
		sets("HTTPClient", driver.WithClientHTTPClient, &http.Client{}),
		sets("LoadBalanced", driver.WithClientLoadBalanced, new(true)),
		sets("LocalThreshold", driver.WithClientLocalThreshold, new(time.Second)),
		sets("LoggerOptions", driver.WithClientLoggerOptions, options.Logger()),
		sets("MaxConnIdleTime", driver.WithClientMaxConnIdleTime, new(time.Second)),
		sets("MaxPoolSize", driver.WithClientMaxPoolSize, new(uint64(1))),
		sets("MinPoolSize", driver.WithClientMinPoolSize, new(uint64(2))),
		sets("MaxConnecting", driver.WithClientMaxConnecting, new(uint64(3))),
		sets("PoolMonitor", driver.WithClientPoolMonitor, &event.PoolMonitor{}),
		sets("Monitor", driver.WithClientMonitor, &event.CommandMonitor{}),
		sets("ServerMonitor", driver.WithClientServerMonitor, &event.ServerMonitor{}),
		sets("ReadConcern", driver.WithClientReadConcern, readconcern.Local()),
		sets("ReadPreference", driver.WithClientReadPreference, readpref.Nearest()),
		sets("BSONOptions", driver.WithClientBSONOptions, &driver.BSONOptions{UseJSONStructTags: true}),
		sets("Registry", driver.WithClientRegistry, bson.NewRegistry()),
		sets("ReplicaSet", driver.WithClientReplicaSet, new("rs")),
		sets("RetryReads", driver.WithClientRetryReads, new(true)),
		sets("RetryWrites", driver.WithClientRetryWrites, new(true)),
		sets("ServerAPIOptions", driver.WithClientServerAPIOptions, options.ServerAPI(options.ServerAPIVersion1)),
		sets("ServerMonitoringMode", driver.WithClientServerMonitoringMode, new("poll")),
		sets("ServerSelectionTimeout", driver.WithClientServerSelectionTimeout, new(time.Second)),
		sets("SRVMaxHosts", driver.WithClientSRVMaxHosts, new(4)),
		sets("SRVServiceName", driver.WithClientSRVServiceName, new("svc")),
		sets("Timeout", driver.WithClientTimeout, new(time.Second)),
		sets("TLSConfig", driver.WithClientTLSConfig, &tls.Config{ServerName: "x"}),
		sets("WriteConcern", driver.WithClientWriteConcern, writeconcern.W1()),
		sets("ZlibLevel", driver.WithClientZlibLevel, new(5)),
		sets("ZstdLevel", driver.WithClientZstdLevel, new(6)),
		sets("MaxAdaptiveRetries", driver.WithClientMaxAdaptiveRetries, new(uint(7))),
		sets("EnableOverloadRetargeting", driver.WithClientEnableOverloadRetargeting, new(true)),
	}
	for _, c := range cases {
		t.Run(c.field, func(t *testing.T) {
			out := &driver.ClientOptions{ClientOptions: &options.ClientOptions{}}
			c.opt(out)
			v := reflect.ValueOf(*out.ClientOptions)
			for field, value := range v.Fields() {
				if field.Name == c.field {
					if !reflect.DeepEqual(value.Interface(), c.value) {
						t.Errorf("%s = %v, want %v", field.Name, value, c.value)
					}
					continue
				}
				if field.IsExported() && !value.IsZero() {
					t.Errorf("%s is set too", field.Name)
				}
			}
		})
	}
}

// TestDatabaseOptions_SetTheirField checks that every database option sets
// the field of the driver's options that it is named after.
func TestDatabaseOptions_SetTheirField(t *testing.T) {
	registry := bson.NewRegistry()
	builder := &options.DatabaseOptionsBuilder{}
	out := &driver.DatabaseOptions{DatabaseOptionsBuilder: builder}
	for _, opt := range []driver.DatabaseOption{
		driver.WithDatabaseReadConcern(readconcern.Local()),
		driver.WithDatabaseWriteConcern(writeconcern.W1()),
		driver.WithDatabaseReadPreference(readpref.Nearest()),
		driver.WithDatabaseBSONOptions(&driver.BSONOptions{NilMapAsEmpty: true}),
		driver.WithDatabaseRegistry(registry),
	} {
		opt(out)
	}

	got := &options.DatabaseOptions{}
	for _, set := range builder.List() {
		if err := set(got); err != nil {
			t.Fatal(err)
		}
	}
	want := &options.DatabaseOptions{
		ReadConcern:    readconcern.Local(),
		WriteConcern:   writeconcern.W1(),
		ReadPreference: readpref.Nearest(),
		BSONOptions:    &driver.BSONOptions{NilMapAsEmpty: true},
		Registry:       registry,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// TestCollectionOptions_SetTheirField checks that every collection option
// sets the field of the driver's options that it is named after.
func TestCollectionOptions_SetTheirField(t *testing.T) {
	registry := bson.NewRegistry()
	builder := options.Collection()
	out := &driver.CollectionOptions{CollectionOptionsBuilder: builder}
	for _, opt := range []driver.CollectionOption{
		driver.WithCollectionReadConcern(readconcern.Local()),
		driver.WithCollectionWriteConcern(writeconcern.W1()),
		driver.WithCollectionReadPreference(readpref.Nearest()),
		driver.WithCollectionBSONOptions(&driver.BSONOptions{NilMapAsEmpty: true}),
		driver.WithCollectionRegistry(registry),
	} {
		opt(out)
	}

	got := &options.CollectionOptions{}
	for _, set := range builder.List() {
		if err := set(got); err != nil {
			t.Fatal(err)
		}
	}
	want := &options.CollectionOptions{
		ReadConcern:    readconcern.Local(),
		WriteConcern:   writeconcern.W1(),
		ReadPreference: readpref.Nearest(),
		BSONOptions:    &driver.BSONOptions{NilMapAsEmpty: true},
		Registry:       registry,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// TestConnect_Registry checks that a client without a registry gets a new
// one, also if nil is passed, and that databases inherit it.
func TestConnect_Registry(t *testing.T) {
	c := connect(t, "mongodb://localhost:27017", driver.WithClientRegistry(nil))
	if c.Registry() == nil {
		t.Fatal("client has no registry")
	}
	db := c.Database("test", driver.WithDatabaseRegistry(nil))
	if db.Registry() != c.Registry() {
		t.Fatal("database does not use the registry of the client")
	}
	collection, err := db.Collection[Person]("people", driver.WithCollectionRegistry(nil))
	if err != nil {
		t.Fatal(err)
	}
	if collection.Registry() != c.Registry() {
		t.Fatal("collection does not use the registry of the client")
	}
}

// TestConnect_InvalidURI checks that an invalid connection string is an
// error.
func TestConnect_InvalidURI(t *testing.T) {
	if _, err := driver.Connect("http://localhost"); err == nil {
		t.Fatal("no error for an invalid connection string")
	}
}

// TestDatabaseMustCollection_PanicsOnError checks that MustCollection
// returns the collection, and panics if Collection returns an error.
func TestDatabaseMustCollection_PanicsOnError(t *testing.T) {
	db := connect(t, "mongodb://localhost:27017").Database("test")
	if got := db.MustCollection[Person]("people").Name(); got != "people" {
		t.Fatalf("Name = %q, want people", got)
	}
	defer func() {
		if err, _ := recover().(error); !errors.Is(err, driver.ErrPointerDocument) {
			t.Fatalf("got %v, want a panic with ErrPointerDocument", err)
		}
	}()
	db.MustCollection[*Person]("people")
}

// mockClient returns a client whose server answers with responses, in this
// order.
func mockClient(t *testing.T, responses ...bson.D) *driver.Client {
	t.Helper()
	return connect(t, "mongodb://localhost:27017", func(o *driver.ClientOptions) {
		if err := xoptions.SetInternalClientOptions(o.ClientOptions, "deployment", drivertest.NewMockDeployment(responses...)); err != nil {
			t.Fatal(err)
		}
	})
}

// mock returns the collection people of a client whose server answers with
// responses, in this order.
func mock(t *testing.T, responses ...bson.D) (*driver.Database, *driver.Collection[Person]) {
	t.Helper()
	db := mockClient(t, responses...).Database("test")
	return db, db.MustCollection[Person]("people")
}

// success returns an answer without an error that contains elems.
func success(elems ...bson.E) bson.D {
	return append(bson.D{{Key: "ok", Value: 1}}, elems...)
}

// failure returns an answer with an error.
func failure() bson.D {
	return bson.D{{Key: "ok", Value: 0}, {Key: "code", Value: 1}, {Key: "errmsg", Value: "failed"}}
}

// batch returns the answer to a query with documents. A cursor id other than
// 0 announces more.
func batch(id int64, name string, documents ...any) bson.D {
	return success(bson.E{Key: "cursor", Value: bson.D{
		{Key: "id", Value: id},
		{Key: "ns", Value: "test.people"},
		{Key: name, Value: append(bson.A{}, documents...)},
	}})
}

var (
	aliceDocument = bson.D{{Key: "_id", Value: "p1"}, {Key: "name", Value: "Alice"}, {Key: "age", Value: 30}}
	bobDocument   = bson.D{{Key: "_id", Value: "p2"}, {Key: "name", Value: "Bob"}, {Key: "age", Value: 40}}
	wrongDocument = bson.D{{Key: "_id", Value: "p3"}, {Key: "age", Value: "not a number"}}

	alice = Person{Base{"p1"}, "Alice", 30}
	bob   = Person{Base{"p2"}, "Bob", 40}
)

// TestCollection_Writes checks the results of the write operations.
func TestCollection_Writes(t *testing.T) {
	ctx := context.Background()
	filter := bson.D{{Key: "_id", Value: "p1"}}
	update := bson.D{{Key: "$set", Value: bson.D{{Key: "age", Value: 31}}}}
	updated := success(bson.E{Key: "n", Value: 1}, bson.E{Key: "nModified", Value: 1})

	cases := map[string]struct {
		response bson.D
		run      func(*driver.Collection[Person]) (any, error)
		want     any
	}{
		"InsertOne": {success(bson.E{Key: "n", Value: 1}), func(c *driver.Collection[Person]) (any, error) {
			out, err := c.InsertOne(ctx, alice)
			if err != nil {
				return nil, err
			}
			return out.InsertedID, nil
		}, "p1"},
		"InsertMany": {success(bson.E{Key: "n", Value: 2}), func(c *driver.Collection[Person]) (any, error) {
			out, err := c.InsertMany(ctx, []Person{alice, bob})
			if err != nil {
				return nil, err
			}
			return out.InsertedIDs, nil
		}, []any{"p1", "p2"}},
		"ReplaceOne": {updated, func(c *driver.Collection[Person]) (any, error) {
			out, err := c.ReplaceOne(ctx, filter, alice)
			if err != nil {
				return nil, err
			}
			return out.ModifiedCount, nil
		}, int64(1)},
		"UpdateByID": {updated, func(c *driver.Collection[Person]) (any, error) {
			out, err := c.UpdateByID(ctx, "p1", update)
			if err != nil {
				return nil, err
			}
			return out.ModifiedCount, nil
		}, int64(1)},
		"UpdateOne": {updated, func(c *driver.Collection[Person]) (any, error) {
			out, err := c.UpdateOne(ctx, filter, update)
			if err != nil {
				return nil, err
			}
			return out.ModifiedCount, nil
		}, int64(1)},
		"UpdateMany": {updated, func(c *driver.Collection[Person]) (any, error) {
			out, err := c.UpdateMany(ctx, filter, update)
			if err != nil {
				return nil, err
			}
			return out.ModifiedCount, nil
		}, int64(1)},
		"DeleteOne": {success(bson.E{Key: "n", Value: 1}), func(c *driver.Collection[Person]) (any, error) {
			out, err := c.DeleteOne(ctx, filter)
			if err != nil {
				return nil, err
			}
			return out.DeletedCount, nil
		}, int64(1)},
		"DeleteMany": {success(bson.E{Key: "n", Value: 3}), func(c *driver.Collection[Person]) (any, error) {
			out, err := c.DeleteMany(ctx, filter)
			if err != nil {
				return nil, err
			}
			return out.DeletedCount, nil
		}, int64(3)},
		"Drop": {success(), func(c *driver.Collection[Person]) (any, error) {
			return nil, c.Drop(ctx)
		}, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, people := mock(t, c.response)
			got, err := c.run(people)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			_, people = mock(t, failure())
			if _, err := c.run(people); err == nil {
				t.Fatal("the error of the server is lost")
			}
		})
	}
}

// TestCollection_SingleDocument checks that operations that return one
// document decode it, and report a missing one as ErrNoDocuments.
func TestCollection_SingleDocument(t *testing.T) {
	ctx := context.Background()
	filter := bson.D{{Key: "_id", Value: "p1"}}
	update := bson.D{{Key: "$set", Value: bson.D{{Key: "age", Value: 31}}}}

	cases := map[string]struct {
		found, missing bson.D
		run            func(*driver.Collection[Person]) (Person, error)
	}{
		"FindOne": {batch(0, "firstBatch", aliceDocument), batch(0, "firstBatch"), func(c *driver.Collection[Person]) (Person, error) {
			return c.FindOne(ctx, filter)
		}},
		"FindOneAndDelete": {success(bson.E{Key: "value", Value: aliceDocument}), success(bson.E{Key: "value", Value: nil}), func(c *driver.Collection[Person]) (Person, error) {
			return c.FindOneAndDelete(ctx, filter)
		}},
		"FindOneAndReplace": {success(bson.E{Key: "value", Value: aliceDocument}), success(bson.E{Key: "value", Value: nil}), func(c *driver.Collection[Person]) (Person, error) {
			return c.FindOneAndReplace(ctx, filter, bob)
		}},
		"FindOneAndUpdate": {success(bson.E{Key: "value", Value: aliceDocument}), success(bson.E{Key: "value", Value: nil}), func(c *driver.Collection[Person]) (Person, error) {
			return c.FindOneAndUpdate(ctx, filter, update)
		}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, people := mock(t, c.found, c.missing)
			if got, err := c.run(people); err != nil || got != alice {
				t.Fatalf("got %+v, %v; want %+v", got, err, alice)
			}
			if got, err := c.run(people); !errors.Is(err, driver.ErrNoDocuments) || got != (Person{}) {
				t.Fatalf("got %+v, %v; want ErrNoDocuments", got, err)
			}
		})
	}
}

// TestCollection_Counts checks the operations that return numbers and
// distinct values.
func TestCollection_Counts(t *testing.T) {
	ctx := context.Background()
	_, people := mock(t,
		batch(0, "firstBatch", bson.D{{Key: "n", Value: 2}}),
		success(bson.E{Key: "n", Value: 5}),
		success(bson.E{Key: "values", Value: bson.A{"Alice", "Bob"}}),
	)
	if n, err := people.CountDocuments(ctx, bson.D{}); err != nil || n != 2 {
		t.Fatalf("CountDocuments = %d, %v; want 2", n, err)
	}
	if n, err := people.EstimatedDocumentCount(ctx); err != nil || n != 5 {
		t.Fatalf("EstimatedDocumentCount = %d, %v; want 5", n, err)
	}
	var names []string
	if err := people.Distinct(ctx, "name", bson.D{}).Decode(&names); err != nil || !reflect.DeepEqual(names, []string{"Alice", "Bob"}) {
		t.Fatalf("Distinct = %v, %v; want [Alice Bob]", names, err)
	}
}

// TestCollection_Queries checks that queries return all documents, and the
// error of the server.
func TestCollection_Queries(t *testing.T) {
	ctx := context.Background()
	cases := map[string]func(*driver.Collection[Person]) ([]Person, error){
		"FindAll": func(c *driver.Collection[Person]) ([]Person, error) {
			return c.FindAll(ctx, bson.D{})
		},
		"Aggregate": func(c *driver.Collection[Person]) ([]Person, error) {
			cursor, err := c.Aggregate(ctx, bson.A{})
			if err != nil {
				return nil, err
			}
			return cursor.All(ctx)
		},
		"AggregateAs": func(c *driver.Collection[Person]) ([]Person, error) {
			cursor, err := driver.AggregateAs[Person](ctx, c, bson.A{})
			if err != nil {
				return nil, err
			}
			return cursor.All(ctx)
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			_, people := mock(t, batch(0, "firstBatch", aliceDocument, bobDocument), batch(0, "firstBatch", wrongDocument), failure())
			if got, err := run(people); err != nil || !reflect.DeepEqual(got, []Person{alice, bob}) {
				t.Fatalf("got %+v, %v; want %+v", got, err, []Person{alice, bob})
			}
			if _, err := run(people); err == nil {
				t.Fatal("no error for a document of another shape")
			}
			if _, err := run(people); err == nil {
				t.Fatal("the error of the server is lost")
			}
		})
	}
}

// TestAggregateAs_PointerDocumentRejected checks that pointer result types
// are rejected.
func TestAggregateAs_PointerDocumentRejected(t *testing.T) {
	_, people := mock(t)
	if _, err := driver.AggregateAs[*Person](context.Background(), people, bson.A{}); !errors.Is(err, driver.ErrPointerDocument) {
		t.Fatalf("got %v, want ErrPointerDocument", err)
	}
}

// TestCursor_Iteration checks that a cursor can be read step by step.
func TestCursor_Iteration(t *testing.T) {
	ctx := context.Background()
	_, people := mock(t, batch(0, "firstBatch", aliceDocument, wrongDocument))
	cursor, err := people.Find(ctx, bson.D{})
	if err != nil {
		t.Fatal(err)
	}
	cursor.SetBatchSize(10)
	if !cursor.Next(ctx) {
		t.Fatalf("no document: %v", cursor.Err())
	}
	if got, err := cursor.Decode(); err != nil || got != alice {
		t.Fatalf("Decode = %+v, %v; want %+v", got, err, alice)
	}
	if n := cursor.RemainingBatchLength(); n != 1 {
		t.Fatalf("RemainingBatchLength = %d, want 1", n)
	}
	if !cursor.TryNext(ctx) {
		t.Fatalf("no second document: %v", cursor.Err())
	}
	if got, err := cursor.Decode(); err == nil || got != (Person{}) {
		t.Fatalf("Decode = %+v, %v; want an error", got, err)
	}
	if cursor.Next(ctx) || cursor.Err() != nil {
		t.Fatalf("a third document, or an error: %v", cursor.Err())
	}
	if cursor.ID() != 0 || cursor.Unwrap() == nil {
		t.Fatal("cursor is not exhausted")
	}
	if err := cursor.Close(ctx); err != nil {
		t.Fatal(err)
	}
}

// TestCursorDocuments_Errors checks that Documents reports documents that
// cannot be decoded and errors of the server, and then stops.
func TestCursorDocuments_Errors(t *testing.T) {
	ctx := context.Background()
	cases := map[string][]bson.D{
		"decode": {batch(0, "firstBatch", aliceDocument, wrongDocument, bobDocument)},
		"server": {batch(7, "firstBatch", aliceDocument), failure(), success()},
	}
	for name, responses := range cases {
		t.Run(name, func(t *testing.T) {
			_, people := mock(t, responses...)
			cursor, err := people.Find(ctx, bson.D{})
			if err != nil {
				t.Fatal(err)
			}
			var documents []Person
			var errs []error
			for document, err := range cursor.Documents(ctx) {
				if err != nil {
					errs = append(errs, err)
					continue
				}
				documents = append(documents, document)
			}
			if !reflect.DeepEqual(documents, []Person{alice}) || len(errs) != 1 {
				t.Fatalf("got %+v and errors %v; want %+v and one error", documents, errs, alice)
			}
		})
	}
}

// TestDatabase_Operations checks the operations of clients and databases.
func TestDatabase_Operations(t *testing.T) {
	ctx := context.Background()
	db, people := mock(t, success())
	if db.Name() != "test" || db.Unwrap().Name() != "test" {
		t.Fatalf("Name = %q, want test", db.Name())
	}
	if people.Unwrap().Name() != "people" {
		t.Fatalf("Name = %q, want people", people.Unwrap().Name())
	}
	if people.Indexes() != people.Unwrap().Indexes() {
		t.Fatal("Indexes belongs to another collection")
	}
	if err := db.Drop(ctx); err != nil {
		t.Fatal(err)
	}

	c := mockClient(t, success(), failure())
	if c.Unwrap() == nil {
		t.Fatal("no driver client")
	}
	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.Ping(ctx); err == nil {
		t.Fatal("the error of the server is lost")
	}
}
