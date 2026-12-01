package schemas

import "github.com/vedadiyan/mango/static"

func DefineUser() static.Schema {
	return static.Schema{Properties: static.Properties{
		"profile": static.Composite{
			Required: []string{"name"},
			Properties: static.Properties{"name": static.Scalar{Type: []static.BasicType{static.TypeString}, Required: true}},
		},
	}}
}