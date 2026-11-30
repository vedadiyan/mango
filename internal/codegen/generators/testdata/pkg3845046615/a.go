package schemas

import "github.com/vedadiyan/mango/static"

func DefineEvent() static.Schema {
	return static.Schema{Properties: static.Properties{
		"at": static.Scalar{Type: []static.BasicType{static.TypeTimeStamp}},
	}}
}