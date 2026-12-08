package schemas

import "github.com/vedadiyan/mango/static"

// DefineUser declares the users collection.
func DefineUser() (string, static.Schema) {
	return "User", static.Schema{
		Title: "User",
		Properties: static.Properties{
			"name": static.Scalar{Type: []static.BasicType{static.TypeString}, Required: true, MaxLen: 64},
			"age":  static.Scalar{Type: []static.BasicType{static.TypeInt}, Min: 0},
			"role": static.Enum[static.String]{Enum: []static.String{"admin", "member"}, Required: true},
		},
		Conditions: static.Conditions{
			{"age": static.Condition{"$gte": 18}},
		},
	}
}

// DefineAuditLog declares the audit_log collection.
func DefineAuditLog() static.Schema {
	return static.Schema{
		Title: "AuditLog",
		Properties: static.Properties{
			"action": static.Scalar{Type: []static.BasicType{static.TypeString}, Required: true},
		},
	}
}
