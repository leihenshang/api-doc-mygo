package model

// 请求的可选取值：集合文件契约里这些字段是裸字符串，合法值原本各写一份
// （写盘校验、界面下拉、MCP schema 各一份），漏改一份不报错，只表现为
// 某个入口选不到或不认某个值。清单只留在这里，其它地方引用它。
//
// 空串是合法空值（未填写 / 跟随默认），不列进清单，由使用处单独放行。

// Methods are the HTTP methods a request may carry.
var Methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

// BodyTypes are the request body kinds.
var BodyTypes = []string{"none", "json", "text", "raw", "form", "multipart"}

// AuthTypes are the auth schemes a request may declare.
var AuthTypes = []string{"none", "inherit", "basic", "bearer", "apikey"}

// MCPAuthTypes is the auth subset an MCP client is offered: basic and apikey
// need the credential rows the UI collects, so an agent that could only name
// them would leave a request that sends no auth.
var MCPAuthTypes = []string{"none", "bearer", "inherit"}

// AuthLocations are where an apikey is sent.
var AuthLocations = []string{"header", "query"}

// Kinds are the request protocols; an empty kind reads as http.
var Kinds = []string{"http", "grpc", "sse", "websocket"}
