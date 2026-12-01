package schemas

import "github.com/vedadiyan/mango/static"

func DefineTask() static.Schema {
	return static.Schema{Properties: static.Properties{
		"labels": static.Array[static.Enum[static.String]]{AllowNull: true, Items: static.Enum[static.String]{Enum: []static.String{"a", "b"}}},
	}}
}