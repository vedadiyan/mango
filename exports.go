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

// Package mango provides schema-driven code generation and BSON encoding
// for MongoDB.
package mango

import "github.com/vedadiyan/mango/internal/hack"

type (
	// Metadata attaches struct tags to a type instead of to each field that
	// uses it. Embed Metadata in a struct with the tags on the embedded field;
	// every field of that struct type is then encoded with those tags:
	//
	//	type Values struct {
	//		mango.Metadata `bson:"values,omitempty"`
	//		SomeKey string
	//	}
	//
	//	type Document struct {
	//		Values Values // encoded as if tagged `bson:"values,omitempty"`
	//	}
	//
	// Metadata fields themselves are never encoded.
	Metadata = hack.Metadata
)
