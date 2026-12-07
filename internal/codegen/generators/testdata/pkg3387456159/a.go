package schemas

import "github.com/vedadiyan/mango/static"

func DefineTask() (string, static.Schema) {
	return "Task", static.Schema{Properties: static.Properties{
		"status": static.Enum[static.String]{Enum: []static.String{"in progress", "in-progress", "done", "Done"}},
	}}
}