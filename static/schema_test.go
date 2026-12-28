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

package static

import "testing"

// TestType_MarkersPanic checks that every schema type implements Type, and
// that its marker method, which must not be called, panics.
func TestType_MarkersPanic(t *testing.T) {
	cases := map[string]Type{
		"Scalar":     Scalar{},
		"Enum":       Enum[String]{},
		"Composite":  Composite{},
		"Combinator": Combinator[OneOf]{},
		"Array":      Array[Scalar]{},
	}
	for name, typ := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			typ.typ()
		})
	}
}
