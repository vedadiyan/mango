package schemas

import "github.com/vedadiyan/mango/static"

func DefineUser() (string, static.Schema) {
	return "User", static.Schema{OneOf: static.Combinator[static.OneOf]{Specs: static.OneOf{
		static.Composite{Properties: static.Properties{
			"address": static.Composite{Properties: static.Properties{
				"city": static.Scalar{Type: []static.BasicType{static.TypeString}},
			}},
		}},
	}}}
}