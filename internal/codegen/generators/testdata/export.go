package testdata

import (
	"github.com/vedadiyan/mango/static"
)

const TestName = "Test"

func DefineExport() (string, static.Schema) {
	return TestName, static.Schema{
		Title:       "Test Title",
		Description: "Test Description",
		Properties: static.Properties{
			"products": static.Array[static.Array[static.Composite]]{
				Items: static.Array[static.Composite]{
					Items: static.Composite{
						Properties: static.Properties{
							"Name": static.Scalar{
								Required: true,
								Type:     static.BasicTypes{static.TypeString},
							},
						},
					},
					AllowNull: true,
				},
				AllowNull: true,
			},
		},
	}
}
