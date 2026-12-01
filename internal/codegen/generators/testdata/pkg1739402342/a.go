package schemas

import "github.com/vedadiyan/mango/static"

func DefineTask() (string, static.Schema) {
	return "Task", static.Schema{Properties: static.Properties{
		"level": static.Enum[static.Int]{Enum: []static.Int{-1, 0, 1}},
		"ratio": static.Enum[static.Float]{Enum: []static.Float{0.5}},
	}}
}