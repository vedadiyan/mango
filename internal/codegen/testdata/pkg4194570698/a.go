package schemas

import "github.com/vedadiyan/mango/static"

func DefinePrice() static.Schema {
	return static.Schema{Properties: static.Properties{
		"price": static.Scalar{Type: []static.BasicType{static.TypeDouble}, MultipleOf: 0.1},
	}}
}