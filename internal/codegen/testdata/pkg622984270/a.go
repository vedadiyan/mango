package schemas

import "github.com/vedadiyan/mango/static"

func DefineTemp() static.Schema {
	return static.Schema{Properties: static.Properties{
		"celsius": static.Scalar{Type: []static.BasicType{static.TypeInt}, Min: -40},
	}}
}