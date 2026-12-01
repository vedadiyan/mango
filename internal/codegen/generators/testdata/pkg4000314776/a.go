package schemas

import "github.com/vedadiyan/mango/static"

func DefineUser() static.Schema {
	return static.Schema{OneOf: static.Combinator[static.OneOf]{Specs: static.OneOf{
		static.Composite{Properties: static.Properties{
			"tags": static.Array[static.Scalar]{Required: true, Items: static.Scalar{Type: []static.BasicType{static.TypeString}}},
		}},
	}}}
}