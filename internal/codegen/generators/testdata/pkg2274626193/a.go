package schemas

import "github.com/vedadiyan/mango/static"

func DefineUser() static.Schema {
	return static.Schema{
		Properties: static.Properties{"age": static.Scalar{Type: []static.BasicType{static.TypeInt}}},
		Conditions: static.Conditions{{"age": static.Condition{"$gte": 18}}},
	}
}