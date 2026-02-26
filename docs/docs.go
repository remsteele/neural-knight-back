package docs

import "github.com/swaggo/swag"

const docTemplate = `{
  "swagger": "2.0",
  "info": {
    "title": "Neural Knight Chess API",
    "version": "1.0",
    "description": "Modular Gin + Postgres + sqlc backend for chess gameplay, rating, history, and chat."
  },
  "basePath": "/",
  "paths": {}
}`

var SwaggerInfo = &swag.Spec{
	Version:          "1.0",
	Host:             "",
	BasePath:         "/",
	Schemes:          []string{},
	Title:            "Neural Knight Chess API",
	Description:      "Modular Gin + Postgres + sqlc backend for chess gameplay, rating, history, and chat.",
	InfoInstanceName: "swagger",
	SwaggerTemplate:  docTemplate,
	LeftDelim:        "{{",
	RightDelim:       "}}",
}

func init() {
	swag.Register(SwaggerInfo.InstanceName(), SwaggerInfo)
}
