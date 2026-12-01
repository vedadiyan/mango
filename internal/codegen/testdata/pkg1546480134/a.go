package schemas

import "github.com/vedadiyan/mango/static"

func DefineUser() (string, static.Schema) {
	return "users", static.Schema{}
}